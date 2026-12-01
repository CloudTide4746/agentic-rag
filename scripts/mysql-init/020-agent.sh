#!/bin/bash
# The official MySQL entrypoint runs this only for an empty data volume.
set -e

MYSQL_PWD="${MYSQL_ROOT_PASSWORD}" mysql --protocol=socket --user=root \
  --execute='CREATE DATABASE agentic_rag CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;'
MYSQL_PWD="${MYSQL_ROOT_PASSWORD}" mysql --protocol=socket --user=root \
  --database=agentic_rag < /opt/agentic-rag/agentic_rag.sql
