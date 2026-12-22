-- 独立助手库，MySQL 8+。前四张表对应 ADK v2.7.0。仅首次建库或核对结构后补建缺失表。
CREATE TABLE IF NOT EXISTS `sessions` (
  `app_name` varchar(191) NOT NULL COMMENT '应用标识',
  `user_id` varchar(191) NOT NULL COMMENT '用户标识',
  `id` varchar(191) NOT NULL COMMENT '记录标识',
  `state` longtext COMMENT '状态',
  `create_time` datetime(6) DEFAULT NULL COMMENT '创建时间，北京时间，微秒精度',
  `update_time` datetime(6) DEFAULT NULL COMMENT '更新时间，北京时间，微秒精度',
  PRIMARY KEY (`app_name`,`user_id`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='ADK会话';
CREATE TABLE IF NOT EXISTS `events` (
  `id` varchar(191) NOT NULL COMMENT '记录标识',
  `app_name` varchar(191) NOT NULL COMMENT '应用标识',
  `user_id` varchar(191) NOT NULL COMMENT '用户标识',
  `session_id` varchar(191) NOT NULL COMMENT '会话标识',
  `invocation_id` varchar(191) DEFAULT NULL COMMENT '调用标识',
  `author` varchar(191) DEFAULT NULL COMMENT '事件作者',
  `actions` longblob COMMENT '状态变更',
  `long_running_tool_ids_json` longtext COMMENT '长任务编号',
  `routes_json` longtext COMMENT '路由',
  `output_json` longtext COMMENT '输出',
  `node_info_json` longtext COMMENT '节点信息',
  `requested_input_json` longtext COMMENT '请求输入',
  `branch` varchar(191) DEFAULT NULL COMMENT '分支',
  `isolation_scope` varchar(191) DEFAULT NULL COMMENT '隔离范围',
  `timestamp` datetime(6) DEFAULT NULL COMMENT '事件时间，北京时间，微秒精度',
  `content` longtext COMMENT '内容',
  `grounding_metadata` longtext COMMENT '检索依据',
  `custom_metadata` longtext COMMENT '自定义元数据',
  `usage_metadata` longtext COMMENT '用量',
  `citation_metadata` longtext COMMENT '引用',
  `input_transcription` longtext COMMENT '输入转录',
  `output_transcription` longtext COMMENT '输出转录',
  `partial` tinyint(1) DEFAULT NULL COMMENT '是否增量',
  `turn_complete` tinyint(1) DEFAULT NULL COMMENT '轮次完成',
  `error_code` varchar(191) DEFAULT NULL COMMENT '错误码',
  `error_message` varchar(191) DEFAULT NULL COMMENT '错误说明',
  `interrupted` tinyint(1) DEFAULT NULL COMMENT '是否中断',
  PRIMARY KEY (`id`,`app_name`,`user_id`,`session_id`),
  KEY `fk_sessions_events` (`app_name`,`user_id`,`session_id`),
  CONSTRAINT `fk_sessions_events` FOREIGN KEY (`app_name`, `user_id`, `session_id`) REFERENCES `sessions` (`app_name`, `user_id`, `id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='ADK事件';
CREATE TABLE IF NOT EXISTS `app_states` (
  `app_name` varchar(191) NOT NULL COMMENT '应用标识',
  `state` longtext COMMENT '状态',
  `update_time` datetime(6) DEFAULT NULL COMMENT '更新时间，北京时间，微秒精度',
  PRIMARY KEY (`app_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='ADK应用状态';
CREATE TABLE IF NOT EXISTS `user_states` (
  `app_name` varchar(191) NOT NULL COMMENT '应用标识',
  `user_id` varchar(191) NOT NULL COMMENT '用户标识',
  `state` longtext COMMENT '状态',
  `update_time` datetime(6) DEFAULT NULL COMMENT '更新时间，北京时间，微秒精度',
  PRIMARY KEY (`app_name`,`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='ADK用户状态';
CREATE TABLE IF NOT EXISTS conversations (
 ordinal BIGINT AUTO_INCREMENT PRIMARY KEY COMMENT '会话分页游标',
 sid CHAR(64) NOT NULL UNIQUE COMMENT '会话幂等标识',
 owner VARCHAR(96) NOT NULL COMMENT '项目和用户',
 assistant VARCHAR(64) NOT NULL COMMENT '助手名称',
 title VARCHAR(128) NOT NULL COMMENT '首轮标题',
 created BIGINT NOT NULL COMMENT '创建时间，Unix 毫秒',
 deleted_at BIGINT NOT NULL DEFAULT 0 COMMENT '删除时间，Unix 毫秒，0 未删除',
 KEY(owner,ordinal)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='会话目录';

CREATE TABLE IF NOT EXISTS runs (
 ordinal BIGINT AUTO_INCREMENT PRIMARY KEY COMMENT '任务分页游标',
 rid CHAR(32) NOT NULL UNIQUE COMMENT '随机任务编号',
 sid CHAR(64) NOT NULL COMMENT '关联 conversations.sid',
 owner VARCHAR(96) NOT NULL COMMENT '项目和用户',
 request_key VARCHAR(80) NOT NULL COMMENT '客户端幂等键',
 digest CHAR(64) NOT NULL COMMENT '输入摘要',
 revision CHAR(64) NOT NULL COMMENT '配置与技能版本',
 status VARCHAR(24) NOT NULL COMMENT '任务状态 queued、running、waiting、deciding、completed、rejected、cancelled、failed、expired、interrupted',
 snapshot MEDIUMBLOB NOT NULL COMMENT '任务快照',
 parent_rid CHAR(32) DEFAULT NULL COMMENT '父回答编号，空串为首轮，NULL 为升级前的顺序记录',
 question_rid CHAR(32) NOT NULL DEFAULT '' COMMENT '重新生成时关联的原始提问运行编号，空串表示自身',
 UNIQUE(sid,request_key), KEY(sid,ordinal), KEY(status,ordinal)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='后台任务';

CREATE TABLE IF NOT EXISTS run_events (
 rid CHAR(32) NOT NULL COMMENT '关联 runs.rid',
 seq BIGINT NOT NULL COMMENT '任务内序号',
 payload MEDIUMBLOB NOT NULL COMMENT '脱敏增量或快照',
 PRIMARY KEY(rid,seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='可重放任务事件';

CREATE TABLE IF NOT EXISTS agent_files (
 fid CHAR(32) PRIMARY KEY COMMENT '随机文件编号',
 sid CHAR(64) NOT NULL COMMENT '关联 conversations.sid',
 owner VARCHAR(96) NOT NULL COMMENT '项目和用户',
 name VARCHAR(128) NOT NULL COMMENT '原始显示名',
 size BIGINT NOT NULL COMMENT '字节数',
 digest CHAR(64) NOT NULL COMMENT '内容摘要'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='文件与产物索引';
