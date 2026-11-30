"""知识库管理路由 — M1（设计书 5.1）"""
import asyncio
import pymysql
from pydantic import BaseModel, Field

from fastapi import APIRouter, BackgroundTasks, Depends, File, HTTPException, UploadFile

from .. import db
from ..services import ingestion
from ..services.document_lock import DocumentBusy, document_lock
from ..internal_auth import require_internal_token

router = APIRouter(
    prefix="/internal/rag/knowledge-bases",
    tags=["internal-rag-knowledge-bases"],
    dependencies=[Depends(require_internal_token)],
)


class EnsureRequest(BaseModel):
    operation_id: str = Field(pattern=r"^kb_[0-9a-f]{32}$")


@router.post("/ensure")
async def ensure_kb(body: EnsureRequest) -> dict:
    """Stable platform operation key reuses the existing unique name constraint."""
    name = "platform_" + body.operation_id
    try:
        await db.aexecute("INSERT INTO kb_database (name, description) VALUES (%s, '')", (name,))
    except pymysql.err.IntegrityError as error:
        if error.args[0] != 1062:
            raise
    row = await db.aquery_one("SELECT id FROM kb_database WHERE name=%s", (name,))
    if row is None:
        raise HTTPException(503, "知识库创建状态尚未确认")
    return row


@router.get("/{kb_id}")
async def describe_kb(kb_id: int) -> dict:
    row = await db.aquery_one(
        "SELECT k.id, (SELECT COUNT(*) FROM kb_document d WHERE d.kb_id=k.id) AS doc_count,"
        " (SELECT COALESCE(SUM(d.chunk_count),0) FROM kb_document d WHERE d.kb_id=k.id AND d.status='ready') AS chunk_count"
        " FROM kb_database k WHERE k.id=%s", (kb_id,),
    )
    if row is None:
        raise HTTPException(404, "知识库不存在")
    return row


@router.get("")
async def list_kbs() -> list[dict]:
    rows = await db.aquery_all(
        """SELECT k.*,
                  (SELECT COUNT(*) FROM kb_document d WHERE d.kb_id = k.id AND d.status = 'ready') AS doc_count,
                  (SELECT COALESCE(SUM(d.chunk_count), 0) FROM kb_document d WHERE d.kb_id = k.id AND d.status = 'ready') AS chunk_count
           FROM kb_database k ORDER BY k.id ASC"""
    )
    return rows


@router.post("", status_code=201)
async def create_kb(body: dict) -> dict:
    name = (body.get("name") or "").strip()
    description = (body.get("description") or "").strip()
    if not name:
        raise HTTPException(400, "知识库名称不能为空")
    dup = await db.aquery_one("SELECT id FROM kb_database WHERE name=%s", (name,))
    if dup:
        raise HTTPException(409, f"知识库名称「{name}」已存在（name 唯一约束）")
    kid = await db.aexecute("INSERT INTO kb_database (name, description) VALUES (%s, %s)", (name, description))
    row = await db.aquery_one(
        """SELECT k.*, 0 AS doc_count, 0 AS chunk_count FROM kb_database k WHERE k.id=%s""", (kid,)
    )
    return row  # type: ignore[return-value]


@router.get("/{kb_id}/documents")
async def list_documents(kb_id: int) -> list[dict]:
    if await db.aquery_one("SELECT id FROM kb_database WHERE id=%s", (kb_id,)) is None:
        raise HTTPException(404, "知识库不存在")
    return await db.aquery_all(
        "SELECT id, kb_id, file_name, file_type, status, chunk_count, error_msg, created_at, updated_at"
        " FROM kb_document WHERE kb_id=%s ORDER BY created_at DESC, id DESC",
        (kb_id,),
    )


@router.post("/{kb_id}/documents", status_code=202)
async def upload_document(kb_id: int, background: BackgroundTasks, file: UploadFile = File(...)) -> dict:
    kb = await db.aquery_one("SELECT id FROM kb_database WHERE id=%s", (kb_id,))
    if kb is None:
        raise HTTPException(404, "知识库不存在")
    try:
        content = await file.read(ingestion.MAX_SIZE + 1)
    finally:
        await file.close()
    try:
        doc_id, _, _ = await asyncio.to_thread(ingestion.save_upload, kb_id, file.filename or "untitled", content)
    except ValueError as e:
        raise HTTPException(400, str(e))
    background.add_task(ingestion.process_document, doc_id)
    doc = await db.aquery_one(
        "SELECT id, kb_id, file_name, file_type, status, chunk_count, error_msg, created_at, updated_at"
        " FROM kb_document WHERE id=%s",
        (doc_id,),
    )
    return doc  # type: ignore[return-value]


@router.delete("/{kb_id}/documents/{doc_id}")
async def delete_document(kb_id: int, doc_id: int) -> dict:
    try:
        async with document_lock(doc_id):
            doc = await db.aquery_one("SELECT id FROM kb_document WHERE id=%s AND kb_id=%s", (doc_id, kb_id))
            if doc is None:
                raise HTTPException(404, "文档不存在")
            await ingestion.delete_document(kb_id, doc_id)
    except DocumentBusy:
        raise HTTPException(409, "文档正在处理，请结束后再操作")
    return {"deleted": doc_id}


@router.post("/{kb_id}/documents/{doc_id}/retry", status_code=202)
async def retry_document(kb_id: int, doc_id: int, background: BackgroundTasks) -> dict:
    try:
        async with document_lock(doc_id):
            doc = await ingestion.reset_for_retry(kb_id, doc_id)
    except DocumentBusy:
        raise HTTPException(409, "文档正在处理，请勿重复提交")
    except ValueError as e:
        raise HTTPException(400, str(e))
    background.add_task(ingestion.process_document, doc_id)
    return doc


@router.get("/{kb_id}/documents/{doc_id}/chunks/page/{page}/{page_size}")
@router.get("/{kb_id}/documents/{doc_id}/chunks")
async def list_document_chunks(kb_id: int, doc_id: int, page: int = 1, page_size: int = 8) -> dict:
    doc = await db.aquery_one("SELECT * FROM kb_document WHERE id=%s AND kb_id=%s", (doc_id, kb_id))
    if doc is None:
        raise HTTPException(404, "文档不存在")
    if doc["status"] != "ready":
        raise HTTPException(400, "文档尚未完成入库，暂无切片")
    page = max(1, page)
    page_size = min(50, max(1, page_size))
    total_row = await db.aquery_one("SELECT COUNT(*) AS n FROM kb_chunk WHERE doc_id=%s", (doc_id,))
    total = int(total_row["n"]) if total_row else 0
    items = await db.aquery_all(
        "SELECT id, doc_id, chunk_no, section_path, content, token_count FROM kb_chunk"
        " WHERE doc_id=%s ORDER BY chunk_no ASC LIMIT %s OFFSET %s",
        (doc_id, page_size, (page - 1) * page_size),
    )
    return {"items": items, "total": total, "page": page, "page_size": page_size}
