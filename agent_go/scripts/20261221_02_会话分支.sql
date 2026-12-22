-- 仅供已建助手库。停写并备份 runs，先确认下列查询无结果，再执行一次 ALTER。新库仅导入 init.sql。
SHOW COLUMNS FROM runs WHERE Field IN ('parent_rid','question_rid');
ALTER TABLE runs
 ADD COLUMN parent_rid CHAR(32) DEFAULT NULL COMMENT '父回答编号，空串为首轮，NULL 为升级前的顺序记录',
 ADD COLUMN question_rid CHAR(32) NOT NULL DEFAULT '' COMMENT '重新生成时关联的原始提问运行编号，空串表示自身',
 ALGORITHM=INSTANT;
-- 无分支时可保留新列回退应用。有分支时旧引擎会混合各分支，禁止直接回退或删除列。
