-- 仅升级已有助手库。先备份 conversations 并确认下列查询无结果，再执行一次 ALTER。
SHOW COLUMNS FROM conversations LIKE 'deleted_at';
ALTER TABLE conversations ADD COLUMN deleted_at BIGINT NOT NULL DEFAULT 0 COMMENT '删除时间，Unix 毫秒，0 未删除', ALGORITHM=INSTANT;
-- 回滚前停写并备份删除标记。旧版本会重新展示已删除会话，存在删除记录时禁止直接回退。
