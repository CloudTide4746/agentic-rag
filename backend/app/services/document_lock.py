"""MySQL connection-owned locks coordinate in-process and cross-process ingestion."""
import asyncio
from contextlib import asynccontextmanager

from .. import db


class DocumentBusy(Exception):
    pass


def _acquire(doc_id: int):
    connection = db.get_conn()
    try:
        with connection.cursor() as cursor:
            cursor.execute("SELECT GET_LOCK(%s, 0) AS acquired", (f"rag:document:{doc_id}",))
            row = cursor.fetchone()
            if row is None or row["acquired"] != 1:
                raise DocumentBusy()
        return connection
    except BaseException:
        connection.close()
        raise


@asynccontextmanager
async def document_lock(doc_id: int):
    # Shield acquisition so cancellation cannot leak its lock-holding connection.
    task = asyncio.create_task(asyncio.to_thread(_acquire, doc_id))
    try:
        connection = await asyncio.shield(task)
    except asyncio.CancelledError:
        try:
            connection = await task
        except DocumentBusy:
            pass
        else:
            await asyncio.to_thread(connection.close)
        raise
    try:
        yield
    finally:
        await asyncio.to_thread(connection.close)
