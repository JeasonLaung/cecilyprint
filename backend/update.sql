-- Starpleats schema and menu migrations derived from the source project.
-- Intentionally excludes old customer, sales team, catalogue and editorial records.
-- Apply manually after schema-base.sql; never at server startup.

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'permissions')
  AND NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'permissions' AND column_name = 'icon'),
  'ALTER TABLE permissions ADD COLUMN icon varchar(64) DEFAULT NULL AFTER path',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @system_menu_id := (
  SELECT id FROM permissions
  WHERE code = 'menu:system' AND deleted_at IS NULL
  LIMIT 1
);

UPDATE permissions
SET name = '国际化设置',
    type = 'menu',
    parent_id = @system_menu_id,
    path = '/system/i18n',
    icon = 'global',
    method = '',
    sort_order = 60,
    status = 'active',
    deleted_at = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE code = 'menu:system:i18n';

INSERT INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
SELECT
  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, NULL, 'menu:system:i18n', '国际化设置', 'menu',
  @system_menu_id, '/system/i18n', 'global', '', 60, 'active'
WHERE @system_menu_id IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM permissions WHERE code = 'menu:system:i18n'
  );

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT roles.id, permissions.id
FROM roles
JOIN permissions ON permissions.code = 'menu:system:i18n' AND permissions.deleted_at IS NULL
WHERE roles.code = 'admin' AND roles.deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS content_entries (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  type varchar(24) NOT NULL,
  locale varchar(16) NOT NULL,
  slug varchar(160) NOT NULL,
  title varchar(255) NOT NULL,
  excerpt text,
  body longtext,
  cover_image varchar(500) DEFAULT NULL,
  icon varchar(32) DEFAULT NULL,
  author varchar(96) DEFAULT NULL,
  seo_title varchar(255) DEFAULT NULL,
  seo_description varchar(500) DEFAULT NULL,
  status varchar(16) DEFAULT 'draft',
  published_at datetime(3) DEFAULT NULL,
  sort_order bigint DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY idx_content_identity (type, locale, slug),
  KEY idx_content_entries_deleted_at (deleted_at),
  KEY idx_content_entries_created_at (created_at),
  KEY idx_content_entries_type (type),
  KEY idx_content_entries_locale (locale),
  KEY idx_content_entries_status (status),
  KEY idx_content_entries_published_at (published_at),
  KEY idx_content_entries_sort_order (sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS salespeople (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  name varchar(100) NOT NULL,
  position varchar(100) DEFAULT NULL,
  phone varchar(50) DEFAULT NULL,
  whats_app varchar(50) DEFAULT NULL,
  email varchar(160) DEFAULT NULL,
  avatar varchar(500) DEFAULT NULL,
  languages text DEFAULT NULL,
  enabled tinyint(1) NOT NULL DEFAULT 0,
  sort_order bigint NOT NULL DEFAULT 0,
  remark varchar(500) DEFAULT NULL,
  PRIMARY KEY (id),
  KEY idx_salespeople_deleted_at (deleted_at),
  KEY idx_salespeople_created_at (created_at),
  KEY idx_salespeople_name (name),
  KEY idx_salespeople_phone (phone),
  KEY idx_salespeople_whats_app (whats_app),
  KEY idx_salespeople_email (email),
  KEY idx_salespeople_enabled (enabled),
  KEY idx_salespeople_sort_order (sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS product_faqs (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  owner_type varchar(16) NOT NULL,
  owner_id bigint unsigned NOT NULL,
  question text NOT NULL,
  answer text NOT NULL,
  sort_order bigint DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_product_faqs_deleted_at (deleted_at),
  KEY idx_product_faqs_created_at (created_at),
  KEY idx_product_faq_owner (owner_type, owner_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS product_images (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  owner_type varchar(16) NOT NULL,
  owner_id bigint unsigned NOT NULL,
  url varchar(255) NOT NULL,
  alt varchar(255) DEFAULT NULL,
  is_primary tinyint(1) DEFAULT 0,
  sort_order bigint DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_product_images_deleted_at (deleted_at),
  KEY idx_product_images_created_at (created_at),
  KEY idx_product_image_owner (owner_type, owner_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS admin_settings (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  `key` varchar(128) NOT NULL,
  value longtext,
  encrypted longtext,
  is_secret tinyint(1) DEFAULT 0,
  group_name varchar(32) DEFAULT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY idx_admin_settings_key (`key`),
  KEY idx_admin_settings_deleted_at (deleted_at),
  KEY idx_admin_settings_created_at (created_at),
  KEY idx_admin_settings_group (group_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'permissions')
  AND NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'permissions' AND column_name = 'icon'),
  'ALTER TABLE permissions ADD COLUMN icon varchar(64) DEFAULT NULL AFTER path',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'seo_settings'),
  'INSERT INTO admin_settings (created_at,updated_at,deleted_at,`key`,value,encrypted,is_secret,group_name) SELECT created_at,updated_at,deleted_at,`key`,value,encrypted,is_secret,group_name FROM seo_settings ON DUPLICATE KEY UPDATE value=VALUES(value),encrypted=VALUES(encrypted),is_secret=VALUES(is_secret),group_name=VALUES(group_name),updated_at=VALUES(updated_at)',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'file_assets' AND index_name = 'idx_file_assets_path' AND COALESCE(sub_part, 0) <> 191),
  'ALTER TABLE file_assets DROP INDEX idx_file_assets_path, ADD UNIQUE INDEX idx_file_assets_path (path(191))',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'seo_crawler_visits' AND index_name = 'idx_seo_crawler_visits_request_path' AND COALESCE(sub_part, 0) <> 191),
  'ALTER TABLE seo_crawler_visits DROP INDEX idx_seo_crawler_visits_request_path, ADD INDEX idx_seo_crawler_visits_request_path (request_path(191))',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'seo_citation_evidences' AND index_name = 'idx_seo_citation_evidences_source_url' AND COALESCE(sub_part, 0) <> 191),
  'ALTER TABLE seo_citation_evidences DROP INDEX idx_seo_citation_evidences_source_url, ADD INDEX idx_seo_citation_evidences_source_url (source_url(191))',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'seo_page_metas' AND index_name = 'idx_seo_page_metas_path' AND COALESCE(sub_part, 0) <> 191),
  'ALTER TABLE seo_page_metas DROP INDEX idx_seo_page_metas_path, ADD UNIQUE INDEX idx_seo_page_metas_path (path(191))',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'operation_logs' AND index_name = 'idx_operation_logs_path' AND COALESCE(sub_part, 0) <> 191),
  'ALTER TABLE operation_logs DROP INDEX idx_operation_logs_path, ADD INDEX idx_operation_logs_path (path(191))',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @system_menu_id := (
  SELECT id FROM permissions
  WHERE code = 'menu:system' AND deleted_at IS NULL
  LIMIT 1
);

UPDATE permissions
SET name = '文件管理',
    type = 'menu',
    parent_id = @system_menu_id,
    path = '/system/files',
    icon = 'folder-open',
    method = '',
    sort_order = 70,
    status = 'active',
    deleted_at = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE code = 'menu:system:files';

INSERT INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
SELECT
  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, NULL, 'menu:system:files', '文件管理', 'menu',
  @system_menu_id, '/system/files', 'folder-open', '', 70, 'active'
WHERE @system_menu_id IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM permissions WHERE code = 'menu:system:files'
  );

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT roles.id, permissions.id
FROM roles
JOIN permissions ON permissions.code = 'menu:system:files' AND permissions.deleted_at IS NULL
WHERE roles.code = 'admin' AND roles.deleted_at IS NULL;

INSERT INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
SELECT CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, NULL, 'menu:content', '内容管理', 'menu', NULL, '', 'read', '', 30, 'active'
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code = 'menu:content');

UPDATE permissions SET deleted_at=NULL, name='内容管理', type='menu', path='', icon='read', sort_order=30, status='active', updated_at=CURRENT_TIMESTAMP WHERE code='menu:content';

SET @content_menu_id := (SELECT id FROM permissions WHERE code='menu:content' AND deleted_at IS NULL LIMIT 1);

INSERT INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
SELECT CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, NULL, 'menu:content:blog', '博客管理', 'menu', @content_menu_id, '/content/blog', '', '', 10, 'active'
WHERE @content_menu_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:content:blog');

UPDATE permissions SET deleted_at=NULL, parent_id=@content_menu_id, name='博客管理', type='menu', path='/content/blog', sort_order=10, status='active', updated_at=CURRENT_TIMESTAMP WHERE code='menu:content:blog';

INSERT INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
SELECT CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, NULL, 'menu:content:knowledge', 'Knowledge 管理', 'menu', @content_menu_id, '/content/knowledge', '', '', 20, 'active'
WHERE @content_menu_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:content:knowledge');

UPDATE permissions SET deleted_at=NULL, parent_id=@content_menu_id, name='Knowledge 管理', type='menu', path='/content/knowledge', sort_order=20, status='active', updated_at=CURRENT_TIMESTAMP WHERE code='menu:content:knowledge';

SET @system_menu_id := (SELECT id FROM permissions WHERE code='menu:system' AND deleted_at IS NULL LIMIT 1);

INSERT INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
SELECT CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, NULL, 'menu:system:salespeople', '销售人员管理', 'menu', @system_menu_id, '/system/salespeople', '', '', 20, 'active'
WHERE @system_menu_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:system:salespeople');

UPDATE permissions SET deleted_at=NULL, parent_id=@system_menu_id, name='销售人员管理', type='menu', path='/system/salespeople', sort_order=20, status='active', updated_at=CURRENT_TIMESTAMP WHERE code='menu:system:salespeople';

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT roles.id, permissions.id FROM roles CROSS JOIN permissions
WHERE roles.code='admin' AND roles.deleted_at IS NULL AND permissions.deleted_at IS NULL;

SET @update_sql := IF(
  EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'permissions')
  AND NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'permissions' AND column_name = 'icon'),
  'ALTER TABLE permissions ADD COLUMN icon varchar(64) DEFAULT NULL AFTER path',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

INSERT IGNORE INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
VALUES
  (NOW(3), NOW(3), NULL, 'menu:dashboard', '总览', 'menu', NULL, '/dashboard', 'dashboard', '', 10, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:product', '商品管理', 'menu', NULL, '', 'appstore', '', 20, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:content', '内容管理', 'menu', NULL, '', 'read', '', 30, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system', '系统管理', 'menu', NULL, '', 'safety', '', 40, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:build', '构建发布', 'menu', NULL, '/build', 'build', '', 50, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:operations', '运营 SEO/GEO', 'menu', NULL, '/operations', 'line-chart', '', 60, 'active');

UPDATE permissions SET deleted_at=NULL, name='总览', type='menu', parent_id=NULL, path='/dashboard', icon='dashboard', method='', sort_order=10, status='active', updated_at=NOW(3) WHERE code='menu:dashboard';

UPDATE permissions SET deleted_at=NULL, name='商品管理', type='menu', parent_id=NULL, path='', icon='appstore', method='', sort_order=20, status='active', updated_at=NOW(3) WHERE code='menu:product';

UPDATE permissions SET deleted_at=NULL, name='内容管理', type='menu', parent_id=NULL, path='', icon='read', method='', sort_order=30, status='active', updated_at=NOW(3) WHERE code='menu:content';

UPDATE permissions SET deleted_at=NULL, name='系统管理', type='menu', parent_id=NULL, path='', icon='safety', method='', sort_order=40, status='active', updated_at=NOW(3) WHERE code='menu:system';

UPDATE permissions SET deleted_at=NULL, name='构建发布', type='menu', parent_id=NULL, path='/build', icon='build', method='', sort_order=50, status='active', updated_at=NOW(3) WHERE code='menu:build';

UPDATE permissions SET deleted_at=NULL, name='运营 SEO/GEO', type='menu', parent_id=NULL, path='/operations', icon='line-chart', method='', sort_order=60, status='active', updated_at=NOW(3) WHERE code='menu:operations';

SET @product_menu_id := (SELECT id FROM permissions WHERE code='menu:product' AND deleted_at IS NULL LIMIT 1);

SET @content_menu_id := (SELECT id FROM permissions WHERE code='menu:content' AND deleted_at IS NULL LIMIT 1);

SET @system_menu_id := (SELECT id FROM permissions WHERE code='menu:system' AND deleted_at IS NULL LIMIT 1);

INSERT IGNORE INTO permissions
  (created_at, updated_at, deleted_at, code, name, type, parent_id, path, icon, method, sort_order, status)
VALUES
  (NOW(3), NOW(3), NULL, 'menu:product:series', '手机系列', 'menu', @product_menu_id, '/product/series', '', '', 10, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:product:models', '手机型号', 'menu', @product_menu_id, '/product/models', '', '', 20, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:product:skus', 'SKU 管理', 'menu', @product_menu_id, '/product/skus', '', '', 30, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:product:grades', '等级定义', 'menu', @product_menu_id, '/product/grades', '', '', 40, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:content:blog', '博客管理', 'menu', @content_menu_id, '/content/blog', '', '', 10, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:content:knowledge', 'Knowledge 管理', 'menu', @content_menu_id, '/content/knowledge', '', '', 20, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:users', '用户管理', 'menu', @system_menu_id, '/system/users', '', '', 10, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:salespeople', '销售人员管理', 'menu', @system_menu_id, '/system/salespeople', '', '', 20, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:roles', '角色管理', 'menu', @system_menu_id, '/system/roles', '', '', 30, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:permissions', '菜单/权限管理', 'menu', @system_menu_id, '/system/permissions', '', '', 40, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:logs', '操作日志', 'menu', @system_menu_id, '/system/logs', '', '', 50, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:i18n', '国际化设置', 'menu', @system_menu_id, '/system/i18n', 'global', '', 60, 'active'),
  (NOW(3), NOW(3), NULL, 'menu:system:files', '文件管理', 'menu', @system_menu_id, '/system/files', 'folder-open', '', 70, 'active');

UPDATE permissions SET deleted_at=NULL, name='手机系列', type='menu', parent_id=@product_menu_id, path='/product/series', icon='', method='', sort_order=10, status='active', updated_at=NOW(3) WHERE code='menu:product:series';

UPDATE permissions SET deleted_at=NULL, name='手机型号', type='menu', parent_id=@product_menu_id, path='/product/models', icon='', method='', sort_order=20, status='active', updated_at=NOW(3) WHERE code='menu:product:models';

UPDATE permissions SET deleted_at=NULL, name='SKU 管理', type='menu', parent_id=@product_menu_id, path='/product/skus', icon='', method='', sort_order=30, status='active', updated_at=NOW(3) WHERE code='menu:product:skus';

UPDATE permissions SET deleted_at=NULL, name='等级定义', type='menu', parent_id=@product_menu_id, path='/product/grades', icon='', method='', sort_order=40, status='active', updated_at=NOW(3) WHERE code='menu:product:grades';

UPDATE permissions SET deleted_at=NULL, name='博客管理', type='menu', parent_id=@content_menu_id, path='/content/blog', icon='', method='', sort_order=10, status='active', updated_at=NOW(3) WHERE code='menu:content:blog';

UPDATE permissions SET deleted_at=NULL, name='Knowledge 管理', type='menu', parent_id=@content_menu_id, path='/content/knowledge', icon='', method='', sort_order=20, status='active', updated_at=NOW(3) WHERE code='menu:content:knowledge';

UPDATE permissions SET deleted_at=NULL, name='用户管理', type='menu', parent_id=@system_menu_id, path='/system/users', icon='', method='', sort_order=10, status='active', updated_at=NOW(3) WHERE code='menu:system:users';

UPDATE permissions SET deleted_at=NULL, name='销售人员管理', type='menu', parent_id=@system_menu_id, path='/system/salespeople', icon='', method='', sort_order=20, status='active', updated_at=NOW(3) WHERE code='menu:system:salespeople';

UPDATE permissions SET deleted_at=NULL, name='角色管理', type='menu', parent_id=@system_menu_id, path='/system/roles', icon='', method='', sort_order=30, status='active', updated_at=NOW(3) WHERE code='menu:system:roles';

UPDATE permissions SET deleted_at=NULL, name='菜单/权限管理', type='menu', parent_id=@system_menu_id, path='/system/permissions', icon='', method='', sort_order=40, status='active', updated_at=NOW(3) WHERE code='menu:system:permissions';

UPDATE permissions SET deleted_at=NULL, name='操作日志', type='menu', parent_id=@system_menu_id, path='/system/logs', icon='', method='', sort_order=50, status='active', updated_at=NOW(3) WHERE code='menu:system:logs';

UPDATE permissions SET deleted_at=NULL, name='国际化设置', type='menu', parent_id=@system_menu_id, path='/system/i18n', icon='global', method='', sort_order=60, status='active', updated_at=NOW(3) WHERE code='menu:system:i18n';

UPDATE permissions SET deleted_at=NULL, name='文件管理', type='menu', parent_id=@system_menu_id, path='/system/files', icon='folder-open', method='', sort_order=70, status='active', updated_at=NOW(3) WHERE code='menu:system:files';

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT roles.id, permissions.id
FROM roles CROSS JOIN permissions
WHERE roles.code='admin'
  AND roles.status='active'
  AND roles.deleted_at IS NULL
  AND permissions.status='active'
  AND permissions.deleted_at IS NULL;

SET FOREIGN_KEY_CHECKS = 0;

DROP TABLE IF EXISTS product_sku_option_values;

DROP TABLE IF EXISTS product_sku_images;

DROP TABLE IF EXISTS product_skus;

DROP TABLE IF EXISTS product_attribute_assignments;

DROP TABLE IF EXISTS product_attribute_value_descriptions;

DROP TABLE IF EXISTS product_attribute_values;

DROP TABLE IF EXISTS product_attribute_descriptions;

DROP TABLE IF EXISTS product_attributes;

DROP TABLE IF EXISTS product_option_value_assignments;

DROP TABLE IF EXISTS product_option_assignments;

DROP TABLE IF EXISTS product_option_value_descriptions;

DROP TABLE IF EXISTS product_option_values;

DROP TABLE IF EXISTS product_option_descriptions;

DROP TABLE IF EXISTS product_options;

DROP TABLE IF EXISTS product_faq_descriptions;

DROP TABLE IF EXISTS product_faqs;

DROP TABLE IF EXISTS product_images;

DROP TABLE IF EXISTS product_descriptions;

DROP TABLE IF EXISTS products;

DROP TABLE IF EXISTS product_series_descriptions;

DROP TABLE IF EXISTS product_series;

DROP TABLE IF EXISTS phone_sk_uimages;

DROP TABLE IF EXISTS phone_sku_images;

DROP TABLE IF EXISTS phone_skus;

DROP TABLE IF EXISTS phone_models;

DROP TABLE IF EXISTS phone_grades;

DROP TABLE IF EXISTS phone_series;

SET FOREIGN_KEY_CHECKS = 1;

CREATE TABLE product_series (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  slug varchar(96) NOT NULL,
  brand varchar(64) DEFAULT 'Apple',
  sort_order int NOT NULL DEFAULT 0,
  status varchar(16) NOT NULL DEFAULT 'active',
  PRIMARY KEY (id), UNIQUE KEY uk_product_series_slug (slug),
  KEY idx_product_series_status (status), KEY idx_product_series_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_series_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  series_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL,
  name varchar(160) NOT NULL, description text, meta_title varchar(255), meta_description varchar(500),
  PRIMARY KEY (id), UNIQUE KEY uk_product_series_locale (series_id,locale),
  KEY idx_product_series_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_series_descriptions_series FOREIGN KEY (series_id) REFERENCES product_series(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE products (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  series_id bigint unsigned NOT NULL, slug varchar(128) NOT NULL, release_year int NOT NULL DEFAULT 0,
  sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
  PRIMARY KEY (id), UNIQUE KEY uk_products_slug (slug), KEY idx_products_series_id (series_id),
  KEY idx_products_release_year (release_year), KEY idx_products_status (status), KEY idx_products_deleted_at (deleted_at),
  CONSTRAINT fk_products_series FOREIGN KEY (series_id) REFERENCES product_series(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL, name varchar(180) NOT NULL,
  short_description varchar(500), description longtext, meta_title varchar(255), meta_description varchar(500), meta_keywords varchar(255),
  PRIMARY KEY (id), UNIQUE KEY uk_product_locale (product_id,locale), KEY idx_product_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_descriptions_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_images (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, url varchar(500) NOT NULL, alt varchar(255), is_primary tinyint(1) NOT NULL DEFAULT 0, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), KEY idx_product_images_product_id (product_id), KEY idx_product_images_deleted_at (deleted_at),
  CONSTRAINT fk_product_images_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_faqs (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), KEY idx_product_faqs_product_id (product_id), KEY idx_product_faqs_deleted_at (deleted_at),
  CONSTRAINT fk_product_faqs_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_faq_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  faq_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL, question text NOT NULL, answer longtext NOT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_product_faq_locale (faq_id,locale), KEY idx_product_faq_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_faq_descriptions_faq FOREIGN KEY (faq_id) REFERENCES product_faqs(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_options (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  code varchar(64) NOT NULL, input_type varchar(24) NOT NULL DEFAULT 'select', sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
  PRIMARY KEY (id), UNIQUE KEY uk_product_options_code (code), KEY idx_product_options_status (status), KEY idx_product_options_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_option_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  option_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL, name varchar(128) NOT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_product_option_locale (option_id,locale), KEY idx_product_option_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_option_descriptions_option FOREIGN KEY (option_id) REFERENCES product_options(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_option_values (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  option_id bigint unsigned NOT NULL, code varchar(96) NOT NULL, color_hex varchar(16), image varchar(500),
  sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
  PRIMARY KEY (id), UNIQUE KEY uk_product_option_value_code (option_id,code), KEY idx_product_option_values_status (status), KEY idx_product_option_values_deleted_at (deleted_at),
  CONSTRAINT fk_product_option_values_option FOREIGN KEY (option_id) REFERENCES product_options(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_option_value_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  option_value_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL, name varchar(128) NOT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_product_option_value_locale (option_value_id,locale), KEY idx_product_option_value_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_option_value_descriptions_value FOREIGN KEY (option_value_id) REFERENCES product_option_values(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_option_value_assignments (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, option_value_id bigint unsigned NOT NULL, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), UNIQUE KEY uk_product_option_value_assignment (product_id,option_value_id), KEY idx_product_option_value_assignments_deleted_at (deleted_at),
  CONSTRAINT fk_product_option_value_assignments_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE,
  CONSTRAINT fk_product_option_value_assignments_value FOREIGN KEY (option_value_id) REFERENCES product_option_values(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_attributes (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  code varchar(64) NOT NULL, sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
  PRIMARY KEY (id), UNIQUE KEY uk_product_attributes_code (code), KEY idx_product_attributes_status (status), KEY idx_product_attributes_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_attribute_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  attribute_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL, name varchar(128) NOT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_product_attribute_locale (attribute_id,locale), KEY idx_product_attribute_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_attribute_descriptions_attribute FOREIGN KEY (attribute_id) REFERENCES product_attributes(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_attribute_values (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  attribute_id bigint unsigned NOT NULL, code varchar(128) NOT NULL, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), UNIQUE KEY uk_product_attribute_value_code (attribute_id,code), KEY idx_product_attribute_values_deleted_at (deleted_at),
  CONSTRAINT fk_product_attribute_values_attribute FOREIGN KEY (attribute_id) REFERENCES product_attributes(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_attribute_value_descriptions (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  attribute_value_id bigint unsigned NOT NULL, locale varchar(16) NOT NULL, name varchar(255) NOT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_product_attribute_value_locale (attribute_value_id,locale), KEY idx_product_attribute_value_descriptions_deleted_at (deleted_at),
  CONSTRAINT fk_product_attribute_value_descriptions_value FOREIGN KEY (attribute_value_id) REFERENCES product_attribute_values(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_attribute_assignments (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, attribute_value_id bigint unsigned NOT NULL, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), UNIQUE KEY uk_product_attribute_assignment (product_id,attribute_value_id), KEY idx_product_attribute_assignments_deleted_at (deleted_at),
  CONSTRAINT fk_product_attribute_assignments_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE,
  CONSTRAINT fk_product_attribute_assignments_value FOREIGN KEY (attribute_value_id) REFERENCES product_attribute_values(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_skus (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, sku_code varchar(160) NOT NULL, slug varchar(180) NOT NULL,
  wholesale_price decimal(12,2) NOT NULL DEFAULT 0, cost_price decimal(12,2) NOT NULL DEFAULT 0,
  stock int NOT NULL DEFAULT 0, moq int NOT NULL DEFAULT 20, warranty_days int NOT NULL DEFAULT 0,
  lead_time_days int NOT NULL DEFAULT 7, weight decimal(10,3) NOT NULL DEFAULT 0,
  sort_order int NOT NULL DEFAULT 0, is_default tinyint(1) NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
  PRIMARY KEY (id), UNIQUE KEY uk_product_skus_code (sku_code), UNIQUE KEY uk_product_skus_slug (slug),
  KEY idx_product_skus_product_id (product_id), KEY idx_product_skus_status (status), KEY idx_product_skus_deleted_at (deleted_at),
  CONSTRAINT fk_product_skus_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_sku_option_values (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  sku_id bigint unsigned NOT NULL, option_value_id bigint unsigned NOT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_product_sku_option_value (sku_id,option_value_id), KEY idx_product_sku_option_values_deleted_at (deleted_at),
  CONSTRAINT fk_product_sku_option_values_sku FOREIGN KEY (sku_id) REFERENCES product_skus(id) ON DELETE CASCADE,
  CONSTRAINT fk_product_sku_option_values_value FOREIGN KEY (option_value_id) REFERENCES product_option_values(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE product_sku_images (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  sku_id bigint unsigned NOT NULL, url varchar(500) NOT NULL, alt varchar(255), file_name varchar(180),
  is_primary tinyint(1) NOT NULL DEFAULT 0, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), KEY idx_product_sku_images_sku_id (sku_id), KEY idx_product_sku_images_deleted_at (deleted_at),
  CONSTRAINT fk_product_sku_images_sku FOREIGN KEY (sku_id) REFERENCES product_skus(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

UPDATE permissions SET code='menu:product:products', name='商品管理', path='/product/products', updated_at=NOW(3)
WHERE code='menu:product:models';

UPDATE permissions SET code='menu:product:options', name='销售规格', path='/product/options', updated_at=NOW(3)
WHERE code='menu:product:grades';

SET @product_menu_id := (SELECT id FROM permissions WHERE code='menu:product' AND deleted_at IS NULL LIMIT 1);

INSERT INTO permissions (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:product:attributes','展示属性','menu',@product_menu_id,'/product/attributes','','',50,'active'
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:product:attributes');

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.code IN ('menu:product:products','menu:product:options','menu:product:attributes')
WHERE r.code='admin' AND r.deleted_at IS NULL AND p.deleted_at IS NULL;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'product_series' AND column_name = 'release_year'),
  'ALTER TABLE product_series ADD COLUMN release_year int NOT NULL DEFAULT 0 AFTER brand',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'product_series' AND column_name = 'primary_image'),
  'ALTER TABLE product_series ADD COLUMN primary_image varchar(500) DEFAULT NULL AFTER release_year',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'product_series' AND index_name = 'idx_product_series_release_year'),
  'ALTER TABLE product_series ADD INDEX idx_product_series_release_year (release_year)',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @iphone_air_series_id := (
  SELECT id FROM product_series WHERE slug = 'iphone-air-series' LIMIT 1
);

SET FOREIGN_KEY_CHECKS = 0;

DROP TABLE IF EXISTS product_option_assignments;

SET FOREIGN_KEY_CHECKS = 1;

CREATE TABLE IF NOT EXISTS product_option_value_assignments (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  product_id bigint unsigned NOT NULL, option_value_id bigint unsigned NOT NULL, sort_order int NOT NULL DEFAULT 0,
  PRIMARY KEY (id), UNIQUE KEY uk_product_option_value_assignment (product_id,option_value_id), KEY idx_product_option_value_assignments_deleted_at (deleted_at),
  CONSTRAINT fk_product_option_value_assignments_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE,
  CONSTRAINT fk_product_option_value_assignments_value FOREIGN KEY (option_value_id) REFERENCES product_option_values(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS price_snapshots (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  batch_id varchar(36) NOT NULL, source varchar(32) NOT NULL, model varchar(180) NOT NULL,
  storage varchar(64), grade varchar(32), quantity int NOT NULL DEFAULT 0,
  unit_price decimal(12,2) NOT NULL, currency varchar(3) NOT NULL DEFAULT 'EUR', closed_at datetime(3) NOT NULL,
  PRIMARY KEY (id), KEY idx_price_snapshots_batch_id (batch_id), KEY idx_price_snapshots_closed_at (closed_at), KEY idx_price_snapshots_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS price_subscribers (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  email varchar(254) NOT NULL, locale varchar(8) NOT NULL DEFAULT 'en', status varchar(16) NOT NULL DEFAULT 'pending',
  confirmation_token_hash varchar(64), unsubscribe_token_hash varchar(64) NOT NULL,
  confirmed_at datetime(3), unsubscribed_at datetime(3), last_sent_at datetime(3),
  consecutive_failures int NOT NULL DEFAULT 0, source_ip_hash varchar(64),
  PRIMARY KEY (id), UNIQUE KEY uk_price_subscribers_email (email), UNIQUE KEY uk_price_subscribers_unsubscribe_token (unsubscribe_token_hash),
  KEY idx_price_subscribers_status (status), KEY idx_price_subscribers_confirmation_token (confirmation_token_hash), KEY idx_price_subscribers_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS price_broadcasts (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  batch_id varchar(36) NOT NULL, status varchar(16) NOT NULL, record_count int NOT NULL DEFAULT 0,
  success_count int NOT NULL DEFAULT 0, failure_count int NOT NULL DEFAULT 0,
  error_message varchar(1000), started_at datetime(3) NOT NULL, finished_at datetime(3),
  PRIMARY KEY (id), UNIQUE KEY uk_price_broadcasts_batch_id (batch_id), KEY idx_price_broadcasts_status (status), KEY idx_price_broadcasts_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS price_deliveries (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  broadcast_id bigint unsigned NOT NULL, subscriber_id bigint unsigned NOT NULL,
  status varchar(16) NOT NULL, error_message varchar(1000), sent_at datetime(3),
  PRIMARY KEY (id), UNIQUE KEY uk_price_delivery (broadcast_id,subscriber_id),
  KEY idx_price_deliveries_status (status), KEY idx_price_deliveries_deleted_at (deleted_at),
  CONSTRAINT fk_price_deliveries_broadcast FOREIGN KEY (broadcast_id) REFERENCES price_broadcasts(id) ON DELETE CASCADE,
  CONSTRAINT fk_price_deliveries_subscriber FOREIGN KEY (subscriber_id) REFERENCES price_subscribers(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO permissions (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:price-updates','订阅者','menu',NULL,'/operations/price-updates','', '',61,'active'
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:price-updates' AND deleted_at IS NULL);

UPDATE permissions SET name='订阅者',updated_at=NOW(3)
WHERE code='menu:price-updates' AND deleted_at IS NULL AND name<>'订阅者';

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.code='menu:price-updates'
WHERE r.code='admin' AND r.deleted_at IS NULL AND p.deleted_at IS NULL;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'salespeople' AND column_name = 'languages'),
  'ALTER TABLE salespeople ADD COLUMN languages text DEFAULT NULL AFTER avatar',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @system_menu_id := (
  SELECT id FROM permissions WHERE code='menu:system' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT
  NOW(3),NOW(3),NULL,'menu:system:email','邮箱配置','menu',@system_menu_id,'/system/email','mail','',80,'active'
WHERE @system_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:system:email');

UPDATE permissions
SET deleted_at=NULL, name='邮箱配置', type='menu', parent_id=@system_menu_id,
    path='/system/email', icon='mail', method='', sort_order=80,
    status='active', updated_at=NOW(3)
WHERE code='menu:system:email';

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT r.id,p.id
FROM roles r
JOIN permissions p ON p.code='menu:system:email' AND p.deleted_at IS NULL
WHERE r.code='admin' AND r.deleted_at IS NULL;

SET @operations_menu_id := (
  SELECT id FROM permissions WHERE code='menu:operations' LIMIT 1
);

UPDATE permissions
SET deleted_at=NULL, name='运营管理', type='menu', parent_id=NULL,
    path='', icon='line-chart', method='', sort_order=60,
    status='active', updated_at=NOW(3)
WHERE code='menu:operations';

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT
  NOW(3),NOW(3),NULL,'menu:operations:seo','SEO/GEO','menu',@operations_menu_id,
  '/operations','','',10,'active'
WHERE @operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:operations:seo');

UPDATE permissions
SET deleted_at=NULL, name='SEO/GEO', type='menu', parent_id=@operations_menu_id,
    path='/operations', icon='', method='', sort_order=10,
    status='active', updated_at=NOW(3)
WHERE code='menu:operations:seo' AND @operations_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT
  NOW(3),NOW(3),NULL,'menu:price-updates','订阅者','menu',@operations_menu_id,
  '/operations/price-updates','','',20,'active'
WHERE @operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:price-updates');

UPDATE permissions
SET deleted_at=NULL, name='订阅者', type='menu', parent_id=@operations_menu_id,
    path='/operations/price-updates', icon='', method='', sort_order=20,
    status='active', updated_at=NOW(3)
WHERE code='menu:price-updates' AND @operations_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT existing_access.role_id, seo_menu.id
FROM role_permissions existing_access
JOIN permissions operations_menu
  ON operations_menu.id=existing_access.permission_id AND operations_menu.code='menu:operations'
JOIN permissions seo_menu
  ON seo_menu.code='menu:operations:seo' AND seo_menu.deleted_at IS NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child
  ON child.code IN ('menu:operations:seo','menu:price-updates') AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

SET @quality_option_id := (SELECT id FROM product_options WHERE code='quality' LIMIT 1);

SET @specs_option_id := (SELECT id FROM product_options WHERE code='specs' LIMIT 1);

SET @sim_option_id := (SELECT id FROM product_options WHERE code='sim' LIMIT 1);

SET @quality_option_id := (SELECT id FROM product_options WHERE code='quality' AND deleted_at IS NULL LIMIT 1);

CREATE TABLE IF NOT EXISTS marketing_templates (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  name varchar(120) NOT NULL, subject varchar(255) NOT NULL, body longtext NOT NULL,
  PRIMARY KEY (id), KEY idx_marketing_templates_name (name), KEY idx_marketing_templates_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS marketing_campaigns (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  kind varchar(32) NOT NULL DEFAULT 'marketing', name varchar(120) NOT NULL, template_id bigint unsigned DEFAULT NULL,
  subject varchar(255) NOT NULL, body longtext NOT NULL, status varchar(16) NOT NULL DEFAULT 'draft',
  recipient_count int NOT NULL DEFAULT 0, success_count int NOT NULL DEFAULT 0, failure_count int NOT NULL DEFAULT 0,
  error_message varchar(1000), started_at datetime(3), finished_at datetime(3),
  PRIMARY KEY (id), KEY idx_marketing_campaigns_kind (kind), KEY idx_marketing_campaigns_name (name), KEY idx_marketing_campaigns_template_id (template_id),
  KEY idx_marketing_campaigns_status (status), KEY idx_marketing_campaigns_deleted_at (deleted_at),
  CONSTRAINT fk_marketing_campaigns_template FOREIGN KEY (template_id) REFERENCES marketing_templates(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS marketing_deliveries (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  campaign_id bigint unsigned NOT NULL, subscriber_id bigint unsigned NOT NULL, email varchar(254) NOT NULL,
  status varchar(16) NOT NULL, error_message varchar(1000), sent_at datetime(3),
  PRIMARY KEY (id), UNIQUE KEY uk_marketing_delivery (campaign_id,subscriber_id),
  KEY idx_marketing_deliveries_status (status), KEY idx_marketing_deliveries_deleted_at (deleted_at),
  CONSTRAINT fk_marketing_deliveries_campaign FOREIGN KEY (campaign_id) REFERENCES marketing_campaigns(id) ON DELETE CASCADE,
  CONSTRAINT fk_marketing_deliveries_subscriber FOREIGN KEY (subscriber_id) REFERENCES price_subscribers(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @marketing_operations_menu_id := (
  SELECT id FROM permissions WHERE code='menu:operations' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:campaigns','营销活动','menu',@marketing_operations_menu_id,
  '/operations/marketing-campaigns','','',30,'active'
WHERE @marketing_operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:campaigns');

UPDATE permissions
SET deleted_at=NULL, name='营销活动', type='menu', parent_id=@marketing_operations_menu_id,
    path='/operations/marketing-campaigns', icon='', method='', sort_order=30,
    status='active', updated_at=NOW(3)
WHERE code='menu:marketing:campaigns' AND @marketing_operations_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:templates','模板管理','menu',@marketing_operations_menu_id,
  '/operations/marketing-templates','','',40,'active'
WHERE @marketing_operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:templates');

UPDATE permissions
SET deleted_at=NULL, name='模板管理', type='menu', parent_id=@marketing_operations_menu_id,
    path='/operations/marketing-templates', icon='', method='', sort_order=40,
    status='active', updated_at=NOW(3)
WHERE code='menu:marketing:templates' AND @marketing_operations_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code IN ('menu:marketing:campaigns','menu:marketing:templates') AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='tracking_token'),
  'ALTER TABLE marketing_deliveries ADD COLUMN tracking_token varchar(64) DEFAULT NULL AFTER error_message', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='first_opened_at'),
  'ALTER TABLE marketing_deliveries ADD COLUMN first_opened_at datetime(3) DEFAULT NULL AFTER sent_at', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='last_opened_at'),
  'ALTER TABLE marketing_deliveries ADD COLUMN last_opened_at datetime(3) DEFAULT NULL AFTER first_opened_at', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='open_count'),
  'ALTER TABLE marketing_deliveries ADD COLUMN open_count int NOT NULL DEFAULT 0 AFTER last_opened_at', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='first_clicked_at'),
  'ALTER TABLE marketing_deliveries ADD COLUMN first_clicked_at datetime(3) DEFAULT NULL AFTER open_count', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='last_clicked_at'),
  'ALTER TABLE marketing_deliveries ADD COLUMN last_clicked_at datetime(3) DEFAULT NULL AFTER first_clicked_at', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND column_name='click_count'),
  'ALTER TABLE marketing_deliveries ADD COLUMN click_count int NOT NULL DEFAULT 0 AFTER last_clicked_at', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='marketing_deliveries' AND index_name='uk_marketing_delivery_tracking_token'),
  'ALTER TABLE marketing_deliveries ADD UNIQUE KEY uk_marketing_delivery_tracking_token (tracking_token)', 'SELECT 1');

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

CREATE TABLE IF NOT EXISTS marketing_delivery_links (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  delivery_id bigint unsigned NOT NULL, tracking_token varchar(64) NOT NULL, url text NOT NULL,
  click_count int NOT NULL DEFAULT 0, first_clicked_at datetime(3) DEFAULT NULL, last_clicked_at datetime(3) DEFAULT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_marketing_delivery_link_token (tracking_token),
  KEY idx_marketing_delivery_links_delivery_id (delivery_id), KEY idx_marketing_delivery_links_deleted_at (deleted_at),
  CONSTRAINT fk_marketing_delivery_links_delivery FOREIGN KEY (delivery_id) REFERENCES marketing_deliveries(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS marketing_events (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  delivery_id bigint unsigned NOT NULL, link_id bigint unsigned DEFAULT NULL, type varchar(16) NOT NULL,
  ip_hash varchar(64) DEFAULT NULL, user_agent varchar(500) DEFAULT NULL,
  PRIMARY KEY (id), KEY idx_marketing_events_delivery_id (delivery_id), KEY idx_marketing_events_link_id (link_id),
  KEY idx_marketing_events_type (type), KEY idx_marketing_events_created_at (created_at), KEY idx_marketing_events_deleted_at (deleted_at),
  CONSTRAINT fk_marketing_events_delivery FOREIGN KEY (delivery_id) REFERENCES marketing_deliveries(id) ON DELETE CASCADE,
  CONSTRAINT fk_marketing_events_link FOREIGN KEY (link_id) REFERENCES marketing_delivery_links(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @marketing_operations_menu_id := (
  SELECT id FROM permissions WHERE code='menu:operations' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:send-logs','发送日志','menu',@marketing_operations_menu_id,
  '/operations/marketing-send-logs','','',50,'active'
WHERE @marketing_operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:send-logs');

UPDATE permissions SET deleted_at=NULL,name='发送日志',type='menu',parent_id=@marketing_operations_menu_id,
  path='/operations/marketing-send-logs',icon='',method='',sort_order=50,status='active',updated_at=NOW(3)
WHERE code='menu:marketing:send-logs' AND @marketing_operations_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:stats','邮件统计','menu',@marketing_operations_menu_id,
  '/operations/marketing-stats','','',60,'active'
WHERE @marketing_operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:stats');

UPDATE permissions SET deleted_at=NULL,name='邮件统计',type='menu',parent_id=@marketing_operations_menu_id,
  path='/operations/marketing-stats',icon='',method='',sort_order=60,status='active',updated_at=NOW(3)
WHERE code='menu:marketing:stats' AND @marketing_operations_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code IN ('menu:marketing:send-logs','menu:marketing:stats') AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

SET @marketing_operations_menu_id := (
  SELECT id FROM permissions WHERE code='menu:operations' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:unsubscribed','退订列表','menu',@marketing_operations_menu_id,
  '/operations/unsubscribed-subscribers','','',70,'active'
WHERE @marketing_operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:unsubscribed');

UPDATE permissions
SET deleted_at=NULL,name='退订列表',type='menu',parent_id=@marketing_operations_menu_id,
  path='/operations/unsubscribed-subscribers',icon='',method='',sort_order=70,status='active',updated_at=NOW(3)
WHERE code='menu:marketing:unsubscribed' AND @marketing_operations_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code='menu:marketing:unsubscribed' AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

SET @legal_content_menu_id := (
  SELECT id FROM permissions WHERE code='menu:content' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:content:legal','法律页面','menu',@legal_content_menu_id,
  '/content/legal','','',30,'active'
WHERE @legal_content_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:content:legal');

UPDATE permissions
SET deleted_at=NULL,name='法律页面',type='menu',parent_id=@legal_content_menu_id,
  path='/content/legal',icon='',method='',sort_order=30,status='active',updated_at=NOW(3)
WHERE code='menu:content:legal' AND @legal_content_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code='menu:content:legal' AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

SET @ai_system_menu_id := (
  SELECT id FROM permissions WHERE code='menu:system' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:system:ai','AI 配置','menu',@ai_system_menu_id,
  '/system/ai','robot','',90,'active'
WHERE @ai_system_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:system:ai');

UPDATE permissions
SET deleted_at=NULL,name='AI 配置',type='menu',parent_id=@ai_system_menu_id,
  path='/system/ai',icon='robot',method='',sort_order=90,status='active',updated_at=NOW(3)
WHERE code='menu:system:ai' AND @ai_system_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code='menu:system:ai' AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

SET @site_system_menu_id := (
  SELECT id FROM permissions WHERE code='menu:system' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:system:site','主站信息','menu',@site_system_menu_id,
  '/system/site','home','',5,'active'
WHERE @site_system_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:system:site');

UPDATE permissions
SET deleted_at=NULL,name='主站信息',type='menu',parent_id=@site_system_menu_id,
  path='/system/site',icon='home',method='',sort_order=5,status='active',updated_at=NOW(3)
WHERE code='menu:system:site' AND @site_system_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code='menu:system:site' AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS crawler_runs (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  status varchar(32) NOT NULL,
  phase varchar(64) NOT NULL DEFAULT '',
  `trigger` varchar(64) NOT NULL DEFAULT 'api',
  source_url varchar(500) NOT NULL DEFAULT '',
  sku_count int NOT NULL DEFAULT 0,
  batch_count int NOT NULL DEFAULT 0,
  image_count int NOT NULL DEFAULT 0,
  error_count int NOT NULL DEFAULT 0,
  page_count int NOT NULL DEFAULT 0,
  message varchar(1000) NOT NULL DEFAULT '',
  error_message text,
  started_at datetime(3) DEFAULT NULL,
  finished_at datetime(3) DEFAULT NULL,
  created_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_crawler_runs_status_started (status, started_at),
  KEY idx_crawler_runs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawler_skus (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  source_key char(64) NOT NULL,
  source_url varchar(500) NOT NULL,
  category varchar(64) NOT NULL,
  model varchar(160) NOT NULL,
  specification varchar(160) NOT NULL DEFAULT '',
  version varchar(160) NOT NULL DEFAULT '',
  memory varchar(64) NOT NULL DEFAULT '',
  `condition` varchar(64) NOT NULL DEFAULT '',
  activation_status varchar(64) NOT NULL DEFAULT '',
  color varchar(255) NOT NULL DEFAULT '',
  tags_json json DEFAULT NULL,
  stock_qty int DEFAULT NULL,
  stock_status varchar(32) NOT NULL DEFAULT 'inquire',
  price_hkd decimal(14,2) DEFAULT NULL,
  price_usd decimal(14,2) DEFAULT NULL,
  price_rmb decimal(14,2) DEFAULT NULL,
  sales_ratio decimal(12,4) DEFAULT NULL,
  raw_data json DEFAULT NULL,
  observed_at datetime(3) NOT NULL,
  first_seen_at datetime(3) NOT NULL,
  last_seen_at datetime(3) NOT NULL,
  active tinyint(1) NOT NULL DEFAULT 1,
  created_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uq_crawler_skus_source_key (source_key),
  KEY idx_crawler_skus_lookup (model, `condition`, memory),
  KEY idx_crawler_skus_active_seen (active, last_seen_at),
  KEY idx_crawler_skus_category (category)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawler_stock_batches (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  source_batch_id varchar(64) NOT NULL,
  slug varchar(255) NOT NULL,
  source_url varchar(500) NOT NULL,
  title varchar(500) NOT NULL DEFAULT '',
  category varchar(64) NOT NULL DEFAULT 'iPhone',
  `condition` varchar(64) NOT NULL DEFAULT '',
  primary_model varchar(160) NOT NULL DEFAULT '',
  models_json json DEFAULT NULL,
  tags_json json DEFAULT NULL,
  image_count int NOT NULL DEFAULT 0,
  raw_data json DEFAULT NULL,
  observed_at datetime(3) NOT NULL,
  first_seen_at datetime(3) NOT NULL,
  last_seen_at datetime(3) NOT NULL,
  active tinyint(1) NOT NULL DEFAULT 1,
  created_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uq_crawler_stock_batches_source_batch_id (source_batch_id),
  KEY idx_crawler_stock_batches_model (primary_model),
  KEY idx_crawler_stock_batches_active_seen (active, last_seen_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawler_images (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  batch_id bigint unsigned NOT NULL,
  source_url varchar(700) NOT NULL,
  local_path varchar(700) NOT NULL,
  model_name varchar(160) NOT NULL DEFAULT '',
  models_json json DEFAULT NULL,
  sort_order int NOT NULL DEFAULT 0,
  mime_type varchar(100) NOT NULL DEFAULT '',
  file_size bigint NOT NULL DEFAULT 0,
  sha256 char(64) NOT NULL DEFAULT '',
  downloaded_at datetime(3) NOT NULL,
  created_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uq_crawler_images_source_url (source_url),
  KEY idx_crawler_images_batch_order (batch_id, sort_order),
  KEY idx_crawler_images_model_name (model_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS crawler_run_events (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  run_id bigint unsigned NOT NULL,
  level varchar(16) NOT NULL,
  phase varchar(64) NOT NULL DEFAULT '',
  message varchar(1000) NOT NULL,
  created_at datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_crawler_run_events_run_id (run_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @update_sql := IF(
  NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'salespeople' AND column_name = 'is_default'),
  'ALTER TABLE salespeople ADD COLUMN is_default tinyint(1) NOT NULL DEFAULT 0 AFTER enabled',
  'SELECT 1'
);

PREPARE update_stmt FROM @update_sql;

EXECUTE update_stmt;

DEALLOCATE PREPARE update_stmt;

ALTER TABLE product_skus MODIFY warranty_days int NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS `inquiries` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `deleted_at` datetime(3) NULL,
  `name` varchar(120) NOT NULL,
  `email` varchar(190) NOT NULL,
  `phone` varchar(40) NOT NULL DEFAULT '',
  `whats_app` varchar(40) NOT NULL DEFAULT '',
  `message` text NOT NULL,
  `locale` varchar(8) NOT NULL DEFAULT 'en',
  `status` varchar(16) NOT NULL DEFAULT 'pending',
  `note` text,
  `processed_at` datetime(3) NULL,
  `processed_by` bigint unsigned NOT NULL DEFAULT 0,
  `operator` varchar(64) NOT NULL DEFAULT '',
  PRIMARY KEY (`id`), KEY `idx_inquiries_created_at` (`created_at`), KEY `idx_inquiries_deleted_at` (`deleted_at`),
  KEY `idx_inquiries_email` (`email`), KEY `idx_inquiries_locale` (`locale`), KEY `idx_inquiries_status` (`status`), KEY `idx_inquiries_processed_by` (`processed_by`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @operations_menu_id := (SELECT id FROM permissions WHERE code='menu:operations' AND deleted_at IS NULL LIMIT 1);

INSERT INTO permissions (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:inquiries','询盘管理','menu',@operations_menu_id,'/operations/inquiries','','',30,'active'
WHERE @operations_menu_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:inquiries');

UPDATE permissions SET deleted_at=NULL,name='询盘管理',type='menu',parent_id=@operations_menu_id,path='/operations/inquiries',sort_order=30,status='active',updated_at=NOW(3)
WHERE code='menu:inquiries' AND @operations_menu_id IS NOT NULL;

SET @inquiries_source_ip_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inquiries' AND COLUMN_NAME = 'source_ip'
);

SET @inquiries_source_ip_sql := IF(
  @inquiries_source_ip_exists = 0,
  'ALTER TABLE `inquiries` ADD COLUMN `source_ip` varchar(45) NOT NULL DEFAULT '''' AFTER `locale`',
  'SELECT 1'
);

PREPARE inquiries_source_ip_stmt FROM @inquiries_source_ip_sql;

EXECUTE inquiries_source_ip_stmt;

DEALLOCATE PREPARE inquiries_source_ip_stmt;

SET @quality_option_id := (
  SELECT id FROM product_options
  WHERE code='quality' AND deleted_at IS NULL
  LIMIT 1
);

SET @quality_option_id := (
  SELECT id FROM product_options
  WHERE code='quality' AND deleted_at IS NULL
  LIMIT 1
);

SET @grade_s_value_id := (
  SELECT id FROM product_option_values
  WHERE option_id=@quality_option_id AND code='grade-s'
  LIMIT 1
);

SET @quality_option_id := (SELECT id FROM product_options WHERE code='quality' AND deleted_at IS NULL LIMIT 1);

SET @sim_option_id := (SELECT id FROM product_options WHERE code='sim' AND deleted_at IS NULL LIMIT 1);

SET @grade_s_value_id := (SELECT id FROM product_option_values WHERE option_id=@quality_option_id AND code='grade-s' AND deleted_at IS NULL LIMIT 1);

SET @grade_a_value_id := (SELECT id FROM product_option_values WHERE option_id=@quality_option_id AND code='grade-a' AND deleted_at IS NULL LIMIT 1);

SET @physical_sim_value_id := (SELECT id FROM product_option_values WHERE option_id=@sim_option_id AND code='physical-sim' AND deleted_at IS NULL LIMIT 1);

DROP TEMPORARY TABLE IF EXISTS tmp_iphone_sku_gallery;

CREATE TEMPORARY TABLE tmp_iphone_sku_gallery (
  product_slug varchar(128) NOT NULL,
  color_code varchar(96) NOT NULL,
  url varchar(500) NOT NULL,
  sort_order int NOT NULL,
  PRIMARY KEY (product_slug,color_code,url)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

DROP TEMPORARY TABLE tmp_iphone_sku_gallery;

SET @quality_option_id := (SELECT id FROM product_options WHERE code='quality' AND deleted_at IS NULL LIMIT 1);

SET @sim_option_id := (SELECT id FROM product_options WHERE code='sim' AND deleted_at IS NULL LIMIT 1);

SET @grade_a_value_id := (SELECT id FROM product_option_values WHERE option_id=@quality_option_id AND code='grade-a' AND deleted_at IS NULL LIMIT 1);

SET @physical_sim_value_id := (SELECT id FROM product_option_values WHERE option_id=@sim_option_id AND code='physical-sim' AND deleted_at IS NULL LIMIT 1);

SET @inquiries_type_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inquiries' AND COLUMN_NAME = 'inquiry_type'
);

SET @inquiries_type_sql := IF(
  @inquiries_type_exists = 0,
  'ALTER TABLE `inquiries` ADD COLUMN `inquiry_type` varchar(16) NOT NULL DEFAULT ''wholesale'' AFTER `locale`, ADD KEY `idx_inquiries_inquiry_type` (`inquiry_type`)',
  'SELECT 1'
);

PREPARE inquiries_type_stmt FROM @inquiries_type_sql;

EXECUTE inquiries_type_stmt;

DEALLOCATE PREPARE inquiries_type_stmt;

SET @notification_system_menu_id := (
  SELECT id FROM permissions WHERE code='menu:system' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:system:notifications','机器人通知','menu',@notification_system_menu_id,
  '/system/notifications','bell','',100,'active'
WHERE @notification_system_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:system:notifications');

UPDATE permissions
SET deleted_at=NULL,name='机器人通知',type='menu',parent_id=@notification_system_menu_id,
  path='/system/notifications',icon='bell',method='',sort_order=100,status='active',updated_at=NOW(3)
WHERE code='menu:system:notifications' AND @notification_system_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, child.id
FROM roles admin_role
JOIN permissions child ON child.code='menu:system:notifications' AND child.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

DROP TEMPORARY TABLE IF EXISTS tmp_iphone17_sage_white_gallery;

CREATE TEMPORARY TABLE tmp_iphone17_sage_white_gallery (
  color_code varchar(96) NOT NULL,
  url varchar(500) NOT NULL,
  sort_order int NOT NULL,
  PRIMARY KEY (color_code,url)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

DROP TEMPORARY TABLE tmp_iphone17_sage_white_gallery;

START TRANSACTION;

SET @quality_option_id := (
  SELECT id FROM product_options
  WHERE code='quality' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

SET @sim_option_id := (
  SELECT id FROM product_options
  WHERE code='sim' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

SET @grade_s_value_id := (
  SELECT id FROM product_option_values
  WHERE option_id=@quality_option_id AND code='grade-s' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

SET @grade_a_value_id := (
  SELECT id FROM product_option_values
  WHERE option_id=@quality_option_id AND code='grade-a' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

SET @grade_b_value_id := (
  SELECT id FROM product_option_values
  WHERE option_id=@quality_option_id AND code='grade-b' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

SET @physical_sim_value_id := (
  SELECT id FROM product_option_values
  WHERE option_id=@sim_option_id AND code='physical-sim' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

SET @e_sim_value_id := (
  SELECT id FROM product_option_values
  WHERE option_id=@sim_option_id AND code='e-sim' AND status='active' AND deleted_at IS NULL
  LIMIT 1
);

DROP TEMPORARY TABLE IF EXISTS tmp_sku_grade_sources;

CREATE TEMPORARY TABLE tmp_sku_grade_sources (
  source_sku_id bigint unsigned NOT NULL,
  base_sku_code varchar(160) NOT NULL,
  base_slug varchar(180) NOT NULL,
  existing_grade_code varchar(16) DEFAULT NULL,
  PRIMARY KEY (source_sku_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

DROP TEMPORARY TABLE IF EXISTS tmp_sku_variant_definitions;

CREATE TEMPORARY TABLE tmp_sku_variant_definitions (
  grade_value_id bigint unsigned NOT NULL,
  sim_value_id bigint unsigned NOT NULL,
  grade_code varchar(16) NOT NULL,
  sim_code varchar(32) NOT NULL,
  variant_sort_order int NOT NULL,
  PRIMARY KEY (grade_value_id,sim_value_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

DROP TEMPORARY TABLE IF EXISTS tmp_sku_variant_clones;

CREATE TEMPORARY TABLE tmp_sku_variant_clones (
  source_sku_id bigint unsigned NOT NULL,
  clone_sku_id bigint unsigned NOT NULL,
  grade_value_id bigint unsigned NOT NULL,
  sim_value_id bigint unsigned NOT NULL,
  PRIMARY KEY (source_sku_id,grade_value_id,sim_value_id),
  UNIQUE KEY uk_tmp_sku_variant_clone (clone_sku_id)
) ENGINE=InnoDB;

DROP TEMPORARY TABLE tmp_sku_variant_clones;

DROP TEMPORARY TABLE tmp_sku_variant_definitions;

DROP TEMPORARY TABLE tmp_sku_grade_sources;

SET @inquiries_source_continent_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inquiries' AND COLUMN_NAME = 'source_continent'
);

SET @inquiries_source_continent_sql := IF(
  @inquiries_source_continent_exists = 0,
  'ALTER TABLE `inquiries` ADD COLUMN `source_continent` varchar(16) NOT NULL DEFAULT '''' AFTER `source_ip`',
  'SELECT 1'
);

PREPARE inquiries_source_continent_stmt FROM @inquiries_source_continent_sql;

EXECUTE inquiries_source_continent_stmt;

DEALLOCATE PREPARE inquiries_source_continent_stmt;

SET @inquiries_source_country_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inquiries' AND COLUMN_NAME = 'source_country'
);

SET @inquiries_source_country_sql := IF(
  @inquiries_source_country_exists = 0,
  'ALTER TABLE `inquiries` ADD COLUMN `source_country` varchar(16) NOT NULL DEFAULT '''' AFTER `source_continent`',
  'SELECT 1'
);

PREPARE inquiries_source_country_stmt FROM @inquiries_source_country_sql;

EXECUTE inquiries_source_country_stmt;

DEALLOCATE PREPARE inquiries_source_country_stmt;

SET @inquiries_source_region_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'inquiries' AND COLUMN_NAME = 'source_region'
);

SET @inquiries_source_region_sql := IF(
  @inquiries_source_region_exists = 0,
  'ALTER TABLE `inquiries` ADD COLUMN `source_region` varchar(64) NOT NULL DEFAULT '''' AFTER `source_country`',
  'SELECT 1'
);

PREPARE inquiries_source_region_stmt FROM @inquiries_source_region_sql;

EXECUTE inquiries_source_region_stmt;

DEALLOCATE PREPARE inquiries_source_region_stmt;

SET @marketing_campaign_kind_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'marketing_campaigns' AND COLUMN_NAME = 'kind'
);

SET @marketing_campaign_kind_sql := IF(
  @marketing_campaign_kind_exists = 0,
  'ALTER TABLE `marketing_campaigns` ADD COLUMN `kind` varchar(32) NOT NULL DEFAULT ''marketing'' AFTER `deleted_at`',
  'SELECT 1'
);

PREPARE marketing_campaign_kind_stmt FROM @marketing_campaign_kind_sql;

EXECUTE marketing_campaign_kind_stmt;

DEALLOCATE PREPARE marketing_campaign_kind_stmt;

SET @marketing_campaign_kind_index_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'marketing_campaigns' AND INDEX_NAME = 'idx_marketing_campaigns_kind'
);

SET @marketing_campaign_kind_index_sql := IF(
  @marketing_campaign_kind_index_exists = 0,
  'ALTER TABLE `marketing_campaigns` ADD INDEX `idx_marketing_campaigns_kind` (`kind`)',
  'SELECT 1'
);

PREPARE marketing_campaign_kind_index_stmt FROM @marketing_campaign_kind_index_sql;

EXECUTE marketing_campaign_kind_index_stmt;

DEALLOCATE PREPARE marketing_campaign_kind_index_stmt;

SET @seo_crawler_sources_read_lines_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'read_lines'
);

SET @seo_crawler_sources_read_lines_sql := IF(
  @seo_crawler_sources_read_lines_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `read_lines` bigint NOT NULL DEFAULT 0 AFTER `matched_lines`',
  'SELECT 1'
);

PREPARE seo_crawler_sources_read_lines_stmt FROM @seo_crawler_sources_read_lines_sql;

EXECUTE seo_crawler_sources_read_lines_stmt;

DEALLOCATE PREPARE seo_crawler_sources_read_lines_stmt;

SET @users_nickname_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'nickname'
);

SET @users_nickname_sql := IF(
  @users_nickname_exists = 0,
  'ALTER TABLE `users` ADD COLUMN `nickname` varchar(64) NOT NULL DEFAULT '''' AFTER `username`',
  'SELECT 1'
);

PREPARE users_nickname_stmt FROM @users_nickname_sql;

EXECUTE users_nickname_stmt;

DEALLOCATE PREPARE users_nickname_stmt;

SET @price_subscriber_access_key_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'access_key'
);

SET @price_subscriber_access_key_sql := IF(
  @price_subscriber_access_key_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `access_key` varchar(32) NULL AFTER `status`',
  'SELECT 1'
);

PREPARE price_subscriber_access_key_stmt FROM @price_subscriber_access_key_sql;

EXECUTE price_subscriber_access_key_stmt;

DEALLOCATE PREPARE price_subscriber_access_key_stmt;

SET @price_subscriber_access_key_index_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND INDEX_NAME = 'uk_price_subscribers_access_key'
);

SET @price_subscriber_access_key_index_sql := IF(
  @price_subscriber_access_key_index_exists = 0,
  'ALTER TABLE `price_subscribers` ADD UNIQUE INDEX `uk_price_subscribers_access_key` (`access_key`)',
  'SELECT 1'
);

PREPARE price_subscriber_access_key_index_stmt FROM @price_subscriber_access_key_index_sql;

EXECUTE price_subscriber_access_key_index_stmt;

DEALLOCATE PREPARE price_subscriber_access_key_index_stmt;

SET @price_subscriber_inventory_updates_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'inventory_updates'
);

SET @price_subscriber_inventory_updates_sql := IF(
  @price_subscriber_inventory_updates_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `inventory_updates` tinyint(1) NOT NULL DEFAULT 1 AFTER `access_key`',
  'SELECT 1'
);

PREPARE price_subscriber_inventory_updates_stmt FROM @price_subscriber_inventory_updates_sql;

EXECUTE price_subscriber_inventory_updates_stmt;

DEALLOCATE PREPARE price_subscriber_inventory_updates_stmt;

SET @price_subscriber_daily_price_updates_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'daily_price_updates'
);

SET @price_subscriber_daily_price_updates_sql := IF(
  @price_subscriber_daily_price_updates_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `daily_price_updates` tinyint(1) NOT NULL DEFAULT 1 AFTER `inventory_updates`',
  'SELECT 1'
);

PREPARE price_subscriber_daily_price_updates_stmt FROM @price_subscriber_daily_price_updates_sql;

EXECUTE price_subscriber_daily_price_updates_stmt;

DEALLOCATE PREPARE price_subscriber_daily_price_updates_stmt;

SET @price_subscriber_marketing_emails_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'marketing_emails'
);

SET @price_subscriber_marketing_emails_sql := IF(
  @price_subscriber_marketing_emails_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `marketing_emails` tinyint(1) NOT NULL DEFAULT 1 AFTER `daily_price_updates`',
  'SELECT 1'
);

PREPARE price_subscriber_marketing_emails_stmt FROM @price_subscriber_marketing_emails_sql;

EXECUTE price_subscriber_marketing_emails_stmt;

DEALLOCATE PREPARE price_subscriber_marketing_emails_stmt;

SET @operations_menu_id := (
  SELECT id FROM permissions WHERE code='menu:operations' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:inventory-price-broadcast','广播管理','menu',@operations_menu_id,
  '/operations/inventory-price-broadcast','','',31,'active'
WHERE @operations_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:inventory-price-broadcast');

UPDATE permissions
SET deleted_at=NULL,name='广播管理',type='menu',parent_id=@operations_menu_id,
  path='/operations/inventory-price-broadcast',icon='',method='',sort_order=31,status='active',updated_at=NOW(3)
WHERE code='menu:inventory-price-broadcast' AND @operations_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, broadcast_menu.id
FROM roles admin_role
JOIN permissions broadcast_menu ON broadcast_menu.code='menu:inventory-price-broadcast' AND broadcast_menu.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT existing_access.role_id, broadcast_menu.id
FROM role_permissions existing_access
JOIN permissions subscriber_menu ON subscriber_menu.id=existing_access.permission_id AND subscriber_menu.code='menu:price-updates'
JOIN permissions broadcast_menu ON broadcast_menu.code='menu:inventory-price-broadcast' AND broadcast_menu.deleted_at IS NULL;

SET @price_subscriber_confirmation_expires_at_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'confirmation_expires_at'
);

SET @price_subscriber_confirmation_expires_at_sql := IF(
  @price_subscriber_confirmation_expires_at_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `confirmation_expires_at` datetime(3) DEFAULT NULL AFTER `confirmation_token_hash`',
  'SELECT 1'
);

PREPARE price_subscriber_confirmation_expires_at_stmt FROM @price_subscriber_confirmation_expires_at_sql;

EXECUTE price_subscriber_confirmation_expires_at_stmt;

DEALLOCATE PREPARE price_subscriber_confirmation_expires_at_stmt;

SET @price_subscriber_source_ip_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'source_ip'
);

SET @price_subscriber_source_ip_sql := IF(
  @price_subscriber_source_ip_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `source_ip` varchar(45) NOT NULL DEFAULT '''' AFTER `source_ip_hash`',
  'SELECT 1'
);

PREPARE price_subscriber_source_ip_stmt FROM @price_subscriber_source_ip_sql;

EXECUTE price_subscriber_source_ip_stmt;

DEALLOCATE PREPARE price_subscriber_source_ip_stmt;

SET @price_subscriber_source_continent_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'source_continent'
);

SET @price_subscriber_source_continent_sql := IF(
  @price_subscriber_source_continent_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `source_continent` varchar(16) NOT NULL DEFAULT '''' AFTER `source_ip`',
  'SELECT 1'
);

PREPARE price_subscriber_source_continent_stmt FROM @price_subscriber_source_continent_sql;

EXECUTE price_subscriber_source_continent_stmt;

DEALLOCATE PREPARE price_subscriber_source_continent_stmt;

SET @price_subscriber_source_country_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'source_country'
);

SET @price_subscriber_source_country_sql := IF(
  @price_subscriber_source_country_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `source_country` varchar(16) NOT NULL DEFAULT '''' AFTER `source_continent`',
  'SELECT 1'
);

PREPARE price_subscriber_source_country_stmt FROM @price_subscriber_source_country_sql;

EXECUTE price_subscriber_source_country_stmt;

DEALLOCATE PREPARE price_subscriber_source_country_stmt;

SET @price_subscriber_source_city_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'price_subscribers' AND COLUMN_NAME = 'source_city'
);

SET @price_subscriber_source_city_sql := IF(
  @price_subscriber_source_city_exists = 0,
  'ALTER TABLE `price_subscribers` ADD COLUMN `source_city` varchar(64) NOT NULL DEFAULT '''' AFTER `source_country`',
  'SELECT 1'
);

PREPARE price_subscriber_source_city_stmt FROM @price_subscriber_source_city_sql;

EXECUTE price_subscriber_source_city_stmt;

DEALLOCATE PREPARE price_subscriber_source_city_stmt;

SET @seo_crawler_sources_traffic_read_lines_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'traffic_read_lines'
);

SET @seo_crawler_sources_traffic_read_lines_sql := IF(
  @seo_crawler_sources_traffic_read_lines_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `traffic_read_lines` bigint NOT NULL DEFAULT 0 AFTER `read_lines`',
  'SELECT 1'
);

PREPARE seo_crawler_sources_traffic_read_lines_stmt FROM @seo_crawler_sources_traffic_read_lines_sql;

EXECUTE seo_crawler_sources_traffic_read_lines_stmt;

DEALLOCATE PREPARE seo_crawler_sources_traffic_read_lines_stmt;

CREATE TABLE IF NOT EXISTS traffic_acquisition_visits (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL,
  updated_at datetime(3) DEFAULT NULL,
  deleted_at datetime(3) DEFAULT NULL,
  log_source_id bigint unsigned NOT NULL,
  platform varchar(32) NOT NULL,
  source varchar(128) NOT NULL,
  medium varchar(64) NOT NULL DEFAULT '',
  campaign varchar(255) NOT NULL DEFAULT '',
  click_id_type varchar(32) NOT NULL DEFAULT '',
  matched_by varchar(32) NOT NULL DEFAULT '',
  landing_path varchar(512) NOT NULL DEFAULT '',
  referrer_host varchar(255) NOT NULL DEFAULT '',
  status_code int NOT NULL DEFAULT 0,
  client_ip varchar(45) NOT NULL DEFAULT '',
  location varchar(255) NOT NULL DEFAULT '',
  event_hash varchar(64) NOT NULL,
  occurred_at bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_traffic_acquisition_event_hash (event_hash),
  KEY idx_traffic_acquisition_deleted_at (deleted_at),
  KEY idx_traffic_acquisition_log_source_id (log_source_id),
  KEY idx_traffic_acquisition_platform (platform),
  KEY idx_traffic_acquisition_source (source),
  KEY idx_traffic_acquisition_medium (medium),
  KEY idx_traffic_acquisition_campaign (campaign(191)),
  KEY idx_traffic_acquisition_click_id_type (click_id_type),
  KEY idx_traffic_acquisition_matched_by (matched_by),
  KEY idx_traffic_acquisition_landing_path (landing_path(191)),
  KEY idx_traffic_acquisition_referrer_host (referrer_host(191)),
  KEY idx_traffic_acquisition_client_ip (client_ip),
  KEY idx_traffic_acquisition_location (location(191)),
  KEY idx_traffic_acquisition_occurred_at (occurred_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @seo_source_collect_ai_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'collect_ai_crawlers'
);

SET @seo_source_collect_ai_sql := IF(
  @seo_source_collect_ai_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `collect_ai_crawlers` tinyint(1) NOT NULL DEFAULT 1 AFTER `enabled`',
  'SELECT 1'
);

PREPARE seo_source_collect_ai_stmt FROM @seo_source_collect_ai_sql;

EXECUTE seo_source_collect_ai_stmt;

DEALLOCATE PREPARE seo_source_collect_ai_stmt;

SET @seo_source_collect_traffic_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'collect_traffic'
);

SET @seo_source_collect_traffic_sql := IF(
  @seo_source_collect_traffic_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `collect_traffic` tinyint(1) NOT NULL DEFAULT 1 AFTER `collect_ai_crawlers`',
  'SELECT 1'
);

PREPARE seo_source_collect_traffic_stmt FROM @seo_source_collect_traffic_sql;

EXECUTE seo_source_collect_traffic_stmt;

DEALLOCATE PREPARE seo_source_collect_traffic_stmt;

SET @seo_source_traffic_matched_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'traffic_matched_lines'
);

SET @seo_source_traffic_matched_sql := IF(
  @seo_source_traffic_matched_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `traffic_matched_lines` bigint NOT NULL DEFAULT 0 AFTER `matched_lines`',
  'SELECT 1'
);

PREPARE seo_source_traffic_matched_stmt FROM @seo_source_traffic_matched_sql;

EXECUTE seo_source_traffic_matched_stmt;

DEALLOCATE PREPARE seo_source_traffic_matched_stmt;

SET @seo_source_read_offset_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'read_offset'
);

SET @seo_source_read_offset_sql := IF(
  @seo_source_read_offset_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `read_offset` bigint NOT NULL DEFAULT 0 AFTER `traffic_read_lines`',
  'SELECT 1'
);

PREPARE seo_source_read_offset_stmt FROM @seo_source_read_offset_sql;

EXECUTE seo_source_read_offset_stmt;

DEALLOCATE PREPARE seo_source_read_offset_stmt;

SET @seo_source_fingerprint_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'file_fingerprint'
);

SET @seo_source_fingerprint_sql := IF(
  @seo_source_fingerprint_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `file_fingerprint` varchar(64) NOT NULL DEFAULT '''' AFTER `read_offset`',
  'SELECT 1'
);

PREPARE seo_source_fingerprint_stmt FROM @seo_source_fingerprint_sql;

EXECUTE seo_source_fingerprint_stmt;

DEALLOCATE PREPARE seo_source_fingerprint_stmt;

SET @seo_source_last_scanned_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'seo_crawler_sources' AND COLUMN_NAME = 'last_scanned_at'
);

SET @seo_source_last_scanned_sql := IF(
  @seo_source_last_scanned_exists = 0,
  'ALTER TABLE `seo_crawler_sources` ADD COLUMN `last_scanned_at` bigint NOT NULL DEFAULT 0 AFTER `file_fingerprint`',
  'SELECT 1'
);

PREPARE seo_source_last_scanned_stmt FROM @seo_source_last_scanned_sql;

EXECUTE seo_source_last_scanned_stmt;

DEALLOCATE PREPARE seo_source_last_scanned_stmt;

UPDATE permissions SET sort_order=50, updated_at=NOW(3) WHERE code='menu:product:options' AND deleted_at IS NULL;

UPDATE permissions SET sort_order=60, updated_at=NOW(3) WHERE code='menu:product:attributes' AND deleted_at IS NULL;

SET @delivery_type_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='type'
);

SET @delivery_type_sql := IF(@delivery_type_exists=0,
  'ALTER TABLE marketing_deliveries ADD COLUMN type varchar(32) NOT NULL DEFAULT ''marketing'' AFTER deleted_at', 'SELECT 1');

PREPARE delivery_type_stmt FROM @delivery_type_sql;

EXECUTE delivery_type_stmt;

DEALLOCATE PREPARE delivery_type_stmt;

SET @delivery_source_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='source_id'
);

SET @delivery_source_sql := IF(@delivery_source_exists=0,
  'ALTER TABLE marketing_deliveries ADD COLUMN source_id bigint unsigned NULL AFTER type', 'SELECT 1');

PREPARE delivery_source_stmt FROM @delivery_source_sql;

EXECUTE delivery_source_stmt;

DEALLOCATE PREPARE delivery_source_stmt;

SET @delivery_attempts_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='attempts'
);

SET @delivery_attempts_sql := IF(@delivery_attempts_exists=0,
  'ALTER TABLE marketing_deliveries ADD COLUMN attempts int NOT NULL DEFAULT 0 AFTER status', 'SELECT 1');

PREPARE delivery_attempts_stmt FROM @delivery_attempts_sql;

EXECUTE delivery_attempts_stmt;

DEALLOCATE PREPARE delivery_attempts_stmt;

ALTER TABLE marketing_deliveries MODIFY COLUMN campaign_id bigint unsigned NULL;

ALTER TABLE marketing_deliveries MODIFY COLUMN subscriber_id bigint unsigned NULL;

ALTER TABLE marketing_deliveries MODIFY COLUMN source_id bigint unsigned NOT NULL;

SET @unified_delivery_index_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND INDEX_NAME='uk_delivery_source_subscriber'
);

SET @unified_delivery_index_sql := IF(@unified_delivery_index_exists=0,
  'ALTER TABLE marketing_deliveries ADD UNIQUE KEY uk_delivery_source_subscriber (type,source_id,subscriber_id), ADD KEY idx_marketing_deliveries_type (type)', 'SELECT 1');

PREPARE unified_delivery_index_stmt FROM @unified_delivery_index_sql;

EXECUTE unified_delivery_index_stmt;

DEALLOCATE PREPARE unified_delivery_index_stmt;

SET @subscriber_disabled_at_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='price_subscribers' AND COLUMN_NAME='disabled_at'
);

SET @subscriber_disabled_at_sql := IF(@subscriber_disabled_at_exists=0,
  'ALTER TABLE price_subscribers ADD COLUMN disabled_at datetime(3) NULL AFTER unsubscribed_at', 'SELECT 1');

PREPARE subscriber_disabled_at_stmt FROM @subscriber_disabled_at_sql;

EXECUTE subscriber_disabled_at_stmt;

DEALLOCATE PREPARE subscriber_disabled_at_stmt;

SET @subscriber_disabled_reason_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='price_subscribers' AND COLUMN_NAME='disabled_reason'
);

SET @subscriber_disabled_reason_sql := IF(@subscriber_disabled_reason_exists=0,
  'ALTER TABLE price_subscribers ADD COLUMN disabled_reason varchar(1000) NOT NULL DEFAULT '''' AFTER disabled_at', 'SELECT 1');

PREPARE subscriber_disabled_reason_stmt FROM @subscriber_disabled_reason_sql;

EXECUTE subscriber_disabled_reason_stmt;

DEALLOCATE PREPARE subscriber_disabled_reason_stmt;

ALTER TABLE marketing_events MODIFY COLUMN type varchar(32) NOT NULL;

SET @marketing_provider_event_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_events' AND COLUMN_NAME='provider_event_id'
);

SET @marketing_provider_event_sql := IF(@marketing_provider_event_exists=0,
  'ALTER TABLE marketing_events ADD COLUMN provider_event_id varchar(128) NULL AFTER type, ADD UNIQUE KEY uk_marketing_provider_event (provider_event_id)', 'SELECT 1');

PREPARE marketing_provider_event_stmt FROM @marketing_provider_event_sql;

EXECUTE marketing_provider_event_stmt;

DEALLOCATE PREPARE marketing_provider_event_stmt;

SET @template_operations_menu_id := (
  SELECT id FROM permissions
  WHERE code='menu:operations' AND deleted_at IS NULL
  LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:templates','模板管理','menu',@template_operations_menu_id,
  '/operations/marketing-templates','','',40,'active'
WHERE @template_operations_menu_id IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM permissions WHERE code='menu:marketing:templates'
  );

UPDATE permissions
SET deleted_at=NULL,
    name='模板管理',
    type='menu',
    parent_id=@template_operations_menu_id,
    path='/operations/marketing-templates',
    icon='',
    method='',
    sort_order=40,
    status='active',
    updated_at=NOW(3)
WHERE code='menu:marketing:templates'
  AND @template_operations_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, template_permission.id
FROM roles admin_role
JOIN permissions template_permission
  ON template_permission.code='menu:marketing:templates'
 AND template_permission.deleted_at IS NULL
WHERE admin_role.code='admin'
  AND admin_role.deleted_at IS NULL;

SET @subscriber_acquisition_type_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='price_subscribers' AND COLUMN_NAME='acquisition_type'
);

SET @subscriber_acquisition_type_sql := IF(@subscriber_acquisition_type_exists=0,
  'ALTER TABLE price_subscribers ADD COLUMN acquisition_type varchar(32) NOT NULL DEFAULT ''self_subscribed'' AFTER email', 'SELECT 1');

PREPARE subscriber_acquisition_type_stmt FROM @subscriber_acquisition_type_sql;

EXECUTE subscriber_acquisition_type_stmt;

DEALLOCATE PREPARE subscriber_acquisition_type_stmt;

SET @subscriber_acquisition_type_index_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='price_subscribers' AND INDEX_NAME='idx_price_subscribers_acquisition_type'
);

SET @subscriber_acquisition_type_index_sql := IF(@subscriber_acquisition_type_index_exists=0,
  'ALTER TABLE price_subscribers ADD KEY idx_price_subscribers_acquisition_type (acquisition_type)', 'SELECT 1');

PREPARE subscriber_acquisition_type_index_stmt FROM @subscriber_acquisition_type_index_sql;

EXECUTE subscriber_acquisition_type_index_stmt;

DEALLOCATE PREPARE subscriber_acquisition_type_index_stmt;

SET @subscriber_access_key_length := (
  SELECT CHARACTER_MAXIMUM_LENGTH FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='price_subscribers' AND COLUMN_NAME='access_key'
);

SET @subscriber_access_key_length_sql := IF(@subscriber_access_key_length<128,
  'ALTER TABLE price_subscribers MODIFY COLUMN access_key varchar(128) NOT NULL', 'SELECT 1');

PREPARE subscriber_access_key_length_stmt FROM @subscriber_access_key_length_sql;

EXECUTE subscriber_access_key_length_stmt;

DEALLOCATE PREPARE subscriber_access_key_length_stmt;

SET @marketing_event_client_ip_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_events' AND COLUMN_NAME='client_ip'
);

SET @marketing_event_client_ip_sql := IF(@marketing_event_client_ip_exists=0,
  'ALTER TABLE marketing_events ADD COLUMN client_ip varchar(45) NOT NULL DEFAULT '''' AFTER ip_hash', 'SELECT 1');

PREPARE marketing_event_client_ip_stmt FROM @marketing_event_client_ip_sql;

EXECUTE marketing_event_client_ip_stmt;

DEALLOCATE PREPARE marketing_event_client_ip_stmt;

SET @marketing_event_continent_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_events' AND COLUMN_NAME='source_continent'
);

SET @marketing_event_continent_sql := IF(@marketing_event_continent_exists=0,
  'ALTER TABLE marketing_events ADD COLUMN source_continent varchar(16) NOT NULL DEFAULT '''' AFTER client_ip', 'SELECT 1');

PREPARE marketing_event_continent_stmt FROM @marketing_event_continent_sql;

EXECUTE marketing_event_continent_stmt;

DEALLOCATE PREPARE marketing_event_continent_stmt;

SET @marketing_event_country_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_events' AND COLUMN_NAME='source_country'
);

SET @marketing_event_country_sql := IF(@marketing_event_country_exists=0,
  'ALTER TABLE marketing_events ADD COLUMN source_country varchar(16) NOT NULL DEFAULT '''' AFTER source_continent', 'SELECT 1');

PREPARE marketing_event_country_stmt FROM @marketing_event_country_sql;

EXECUTE marketing_event_country_stmt;

DEALLOCATE PREPARE marketing_event_country_stmt;

SET @marketing_event_city_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_events' AND COLUMN_NAME='source_city'
);

SET @marketing_event_city_sql := IF(@marketing_event_city_exists=0,
  'ALTER TABLE marketing_events ADD COLUMN source_city varchar(96) NOT NULL DEFAULT '''' AFTER source_country', 'SELECT 1');

PREPARE marketing_event_city_stmt FROM @marketing_event_city_sql;

EXECUTE marketing_event_city_stmt;

DEALLOCATE PREPARE marketing_event_city_stmt;

SET @subscriber_unsubscribed_by_user_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='price_subscribers' AND COLUMN_NAME='unsubscribed_by_user'
);

SET @subscriber_unsubscribed_by_user_sql := IF(@subscriber_unsubscribed_by_user_exists=0,
  'ALTER TABLE price_subscribers ADD COLUMN unsubscribed_by_user tinyint(1) NOT NULL DEFAULT 0 AFTER unsubscribed_at', 'SELECT 1');

PREPARE subscriber_unsubscribed_by_user_stmt FROM @subscriber_unsubscribed_by_user_sql;

EXECUTE subscriber_unsubscribed_by_user_stmt;

DEALLOCATE PREPARE subscriber_unsubscribed_by_user_stmt;

CREATE TABLE IF NOT EXISTS email_drafts (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  recipients text NOT NULL, subject varchar(255) NOT NULL, body longtext NOT NULL,
  status varchar(16) NOT NULL DEFAULT 'draft', recipient_count int NOT NULL DEFAULT 0,
  success_count int NOT NULL DEFAULT 0, failure_count int NOT NULL DEFAULT 0,
  error_message varchar(1000) NOT NULL DEFAULT '', started_at datetime(3) DEFAULT NULL, finished_at datetime(3) DEFAULT NULL,
  PRIMARY KEY (id), KEY idx_email_drafts_status (status), KEY idx_email_drafts_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS email_inbox_messages (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  provider_message_id varchar(255) DEFAULT NULL, from_email varchar(254) NOT NULL, from_name varchar(255) NOT NULL DEFAULT '',
  to_email varchar(254) NOT NULL, subject varchar(255) NOT NULL DEFAULT '', text_body longtext, html_body longtext,
  received_at datetime(3) NOT NULL, read_at datetime(3) DEFAULT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_email_inbox_messages_provider_message_id (provider_message_id),
  KEY idx_email_inbox_messages_from_email (from_email), KEY idx_email_inbox_messages_to_email (to_email),
  KEY idx_email_inbox_messages_received_at (received_at), KEY idx_email_inbox_messages_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS email_messages (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  folder varchar(16) NOT NULL, previous_folder varchar(16) NOT NULL DEFAULT '', direction varchar(16) NOT NULL,
  provider_message_id varchar(255) DEFAULT NULL, from_email varchar(254) NOT NULL DEFAULT '', from_name varchar(255) NOT NULL DEFAULT '',
  subject varchar(255) NOT NULL DEFAULT '', text_body longtext, html_body longtext, thread_id bigint unsigned DEFAULT NULL, in_reply_to_id bigint unsigned DEFAULT NULL,
  received_at datetime(3) DEFAULT NULL, sent_at datetime(3) DEFAULT NULL, read_at datetime(3) DEFAULT NULL,
  PRIMARY KEY (id), UNIQUE KEY uk_email_messages_provider_message_id (provider_message_id),
  KEY idx_email_messages_folder (folder), KEY idx_email_messages_direction (direction), KEY idx_email_messages_thread_id (thread_id),
  KEY idx_email_messages_received_at (received_at), KEY idx_email_messages_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS email_recipients (
  id bigint unsigned NOT NULL AUTO_INCREMENT,
  created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
  message_id bigint unsigned NOT NULL, email varchar(254) NOT NULL, name varchar(255) NOT NULL DEFAULT '', kind varchar(8) NOT NULL,
  PRIMARY KEY (id), KEY idx_email_recipients_message_id (message_id), KEY idx_email_recipients_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @operations_menu_id := (
  SELECT id FROM permissions WHERE code='menu:operations' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:email-management','邮件管理','menu',NULL,
  '','mail','',40,'active'
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:email-management');

UPDATE permissions
SET deleted_at=NULL,name='邮件管理',type='menu',parent_id=NULL,
    path='',icon='mail',method='',sort_order=40,status='active',updated_at=NOW(3)
WHERE code='menu:email-management';

SET @email_management_menu_id := (
  SELECT id FROM permissions WHERE code='menu:email-management' AND deleted_at IS NULL LIMIT 1
);

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:email-management:compose','发邮件','menu',@email_management_menu_id,
  '/email/compose','','',10,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:email-management:compose');

UPDATE permissions
SET deleted_at=NULL,name='发邮件',type='menu',parent_id=@email_management_menu_id,
    path='/email/compose',icon='',method='',sort_order=10,status='active',updated_at=NOW(3)
WHERE code='menu:email-management:compose' AND @email_management_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:email-management:inbox','收件箱','menu',@email_management_menu_id,
  '/email/inbox','','',30,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:email-management:inbox');

UPDATE permissions
SET deleted_at=NULL,name='收件箱',type='menu',parent_id=@email_management_menu_id,
    path='/email/inbox',icon='',method='',sort_order=30,status='active',updated_at=NOW(3)
WHERE code='menu:email-management:inbox' AND @email_management_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:email-management:trash','垃圾箱','menu',@email_management_menu_id,
  '/email/trash','','',80,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:email-management:trash');

UPDATE permissions
SET deleted_at=NULL,name='垃圾箱',type='menu',parent_id=@email_management_menu_id,
    path='/email/trash',icon='',method='',sort_order=80,status='active',updated_at=NOW(3)
WHERE code='menu:email-management:trash' AND @email_management_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:email-management:drafts','草稿箱','menu',@email_management_menu_id,
  '/email/drafts','','',20,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:email-management:drafts');

UPDATE permissions
SET deleted_at=NULL,name='草稿箱',type='menu',parent_id=@email_management_menu_id,
    path='/email/drafts',icon='',method='',sort_order=20,status='active',updated_at=NOW(3)
WHERE code='menu:email-management:drafts' AND @email_management_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:email-management:sent','发件箱','menu',@email_management_menu_id,
  '/email/sent','','',30,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:email-management:sent');

UPDATE permissions
SET deleted_at=NULL,name='发件箱',type='menu',parent_id=@email_management_menu_id,
    path='/email/sent',icon='',method='',sort_order=30,status='active',updated_at=NOW(3)
WHERE code='menu:email-management:sent' AND @email_management_menu_id IS NOT NULL;

UPDATE permissions
SET sort_order=40,updated_at=NOW(3)
WHERE code='menu:email-management:inbox' AND @email_management_menu_id IS NOT NULL;

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:templates','模板管理','menu',@email_management_menu_id,
  '/email/templates','','',30,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:templates');

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:send-logs','发送日志','menu',@email_management_menu_id,
  '/email/send-logs','','',40,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:send-logs');

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:stats','邮件统计','menu',@email_management_menu_id,
  '/email/stats','','',50,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:stats');

INSERT INTO permissions
  (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:marketing:unsubscribed','退订列表','menu',@email_management_menu_id,
  '/email/unsubscribed','','',60,'active'
WHERE @email_management_menu_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:marketing:unsubscribed');

UPDATE permissions
SET parent_id=@operations_menu_id,name='订阅者',path='/operations/price-updates',sort_order=30,updated_at=NOW(3)
WHERE code='menu:price-updates' AND @operations_menu_id IS NOT NULL;

UPDATE permissions
SET parent_id=@email_management_menu_id,name='模板管理',path='/email/templates',sort_order=40,updated_at=NOW(3)
WHERE code='menu:marketing:templates' AND @email_management_menu_id IS NOT NULL;

UPDATE permissions
SET parent_id=@email_management_menu_id,name='发送日志',path='/email/send-logs',sort_order=50,updated_at=NOW(3)
WHERE code='menu:marketing:send-logs' AND @email_management_menu_id IS NOT NULL;

UPDATE permissions
SET parent_id=@email_management_menu_id,name='邮件统计',path='/email/stats',sort_order=60,updated_at=NOW(3)
WHERE code='menu:marketing:stats' AND @email_management_menu_id IS NOT NULL;

UPDATE permissions
SET parent_id=@email_management_menu_id,name='退订列表',path='/email/unsubscribed',sort_order=70,updated_at=NOW(3)
WHERE code='menu:marketing:unsubscribed' AND @email_management_menu_id IS NOT NULL;

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT admin_role.id, email_permission.id
FROM roles admin_role
JOIN permissions email_permission
  ON email_permission.code IN ('menu:email-management','menu:email-management:compose','menu:email-management:drafts','menu:email-management:sent','menu:email-management:inbox','menu:email-management:trash')
 AND email_permission.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS site_mailboxes (
 id bigint unsigned NOT NULL AUTO_INCREMENT, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 name varchar(100) NOT NULL, email varchar(254) NOT NULL, from_name varchar(255), provider varchar(16) NOT NULL,
 resend_api_key text, smtp_host varchar(255), smtp_port int, smtp_username varchar(255), smtp_password text,
 smtp_encryption varchar(16), smtp_skip_tls_verify boolean NOT NULL DEFAULT false, enabled boolean NOT NULL DEFAULT true,
 PRIMARY KEY(id), UNIQUE KEY idx_site_mailboxes_email(email), KEY idx_site_mailboxes_deleted_at(deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS site_mailbox_bindings (
 id bigint unsigned NOT NULL AUTO_INCREMENT, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 mailbox_id bigint unsigned NOT NULL, user_id bigint unsigned NOT NULL,
 PRIMARY KEY(id), UNIQUE KEY idx_site_mailbox_user(mailbox_id,user_id), KEY idx_site_mailbox_bindings_user_id(user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS email_contacts (
 id bigint unsigned NOT NULL AUTO_INCREMENT, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 name varchar(255), email varchar(254) NOT NULL, notes text,
 PRIMARY KEY(id), UNIQUE KEY idx_email_contacts_email(email), KEY idx_email_contacts_deleted_at(deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='email_messages' AND COLUMN_NAME='from_mailbox_id')=0,'ALTER TABLE email_messages ADD COLUMN from_mailbox_id bigint unsigned NULL, ADD KEY idx_email_messages_from_mailbox_id(from_mailbox_id)','SELECT 1');

PREPARE s FROM @stmt;

EXECUTE s;

DEALLOCATE PREPARE s;


SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='email_messages' AND COLUMN_NAME='send_separately')=0,'ALTER TABLE email_messages ADD COLUMN send_separately boolean NOT NULL DEFAULT false','SELECT 1');

PREPARE s FROM @stmt;

EXECUTE s;

DEALLOCATE PREPARE s;

SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='email_messages' AND COLUMN_NAME='created_by_user_id')=0,'ALTER TABLE email_messages ADD COLUMN created_by_user_id bigint unsigned NOT NULL DEFAULT 0, ADD KEY idx_email_messages_created_by_user_id(created_by_user_id)','SELECT 1');

PREPARE s FROM @stmt;

EXECUTE s;

DEALLOCATE PREPARE s;

SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='email_messages' AND COLUMN_NAME='attachments')=0,'ALTER TABLE email_messages ADD COLUMN attachments text NULL','SELECT 1');

PREPARE s FROM @stmt;

EXECUTE s;

DEALLOCATE PREPARE s;

INSERT INTO permissions(created_at,updated_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),'menu:email-management:contacts','通讯录','menu',p.id,'/email/contacts','contacts','',35,'active'
FROM permissions p WHERE p.code='menu:email-management' AND NOT EXISTS(SELECT 1 FROM permissions WHERE code='menu:email-management:contacts');

UPDATE permissions p JOIN permissions parent ON parent.code='menu:email-management'
SET p.parent_id=parent.id,p.name='通讯录',p.path='/email/contacts',p.sort_order=35,p.status='active',p.deleted_at=NULL
WHERE p.code='menu:email-management:contacts';

INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.code='menu:email-management:contacts' WHERE r.code='admin';

INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT rp.role_id, contacts.id FROM role_permissions rp
JOIN permissions compose ON compose.id=rp.permission_id AND compose.code IN ('menu:email-management:compose','menu:email-management:inbox','menu:email-management:sent')
JOIN permissions contacts ON contacts.code='menu:email-management:contacts';

INSERT INTO permissions(created_at,updated_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),'menu:system:site-mailboxes','本站邮箱列表','menu',p.id,'/system/site-mailboxes','mail','',85,'active'
FROM permissions p WHERE p.code='menu:system' AND NOT EXISTS(SELECT 1 FROM permissions WHERE code='menu:system:site-mailboxes');

INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.code='menu:system:site-mailboxes' WHERE r.code='admin';

SET @delivery_type_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='type'
);

SET @delivery_type_sql := IF(@delivery_type_exists=0,
  'ALTER TABLE marketing_deliveries ADD COLUMN type varchar(32) NOT NULL DEFAULT ''marketing'' AFTER deleted_at', 'SELECT 1');

PREPARE delivery_type_stmt FROM @delivery_type_sql;

EXECUTE delivery_type_stmt;

DEALLOCATE PREPARE delivery_type_stmt;

SET @delivery_source_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='source_id'
);

SET @delivery_source_sql := IF(@delivery_source_exists=0,
  'ALTER TABLE marketing_deliveries ADD COLUMN source_id bigint unsigned NULL AFTER type', 'SELECT 1');

PREPARE delivery_source_stmt FROM @delivery_source_sql;

EXECUTE delivery_source_stmt;

DEALLOCATE PREPARE delivery_source_stmt;

SET @delivery_attempts_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='attempts'
);

SET @delivery_attempts_sql := IF(@delivery_attempts_exists=0,
  'ALTER TABLE marketing_deliveries ADD COLUMN attempts int NOT NULL DEFAULT 0 AFTER status', 'SELECT 1');

PREPARE delivery_attempts_stmt FROM @delivery_attempts_sql;

EXECUTE delivery_attempts_stmt;

DEALLOCATE PREPARE delivery_attempts_stmt;

ALTER TABLE marketing_deliveries MODIFY COLUMN campaign_id bigint unsigned NULL;

ALTER TABLE marketing_deliveries MODIFY COLUMN subscriber_id bigint unsigned NULL;

ALTER TABLE marketing_deliveries MODIFY COLUMN source_id bigint unsigned NOT NULL;

SET @unified_delivery_index_exists := (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND INDEX_NAME='uk_delivery_source_subscriber'
);

SET @unified_delivery_index_sql := IF(@unified_delivery_index_exists=0,
  'ALTER TABLE marketing_deliveries ADD UNIQUE KEY uk_delivery_source_subscriber (type,source_id,subscriber_id), ADD KEY idx_marketing_deliveries_type (type)', 'SELECT 1');

PREPARE unified_delivery_index_stmt FROM @unified_delivery_index_sql;

EXECUTE unified_delivery_index_stmt;

DEALLOCATE PREPARE unified_delivery_index_stmt;

SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='site_mailboxes' AND COLUMN_NAME='imap_host')=0,
 'ALTER TABLE site_mailboxes ADD COLUMN imap_host varchar(255) NULL, ADD COLUMN imap_port int NULL, ADD COLUMN imap_username varchar(255) NULL, ADD COLUMN imap_password text NULL, ADD COLUMN imap_encryption varchar(16) NULL, ADD COLUMN relayme_key_id varchar(128) NULL, ADD COLUMN relayme_secret text NULL, ADD UNIQUE KEY idx_site_mailboxes_relayme_key_id(relayme_key_id)', 'SELECT 1');

PREPARE s FROM @stmt;

EXECUTE s;

DEALLOCATE PREPARE s;

SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='email_messages' AND COLUMN_NAME='raw_file')=0,
 'ALTER TABLE email_messages ADD COLUMN raw_file varchar(500) NULL', 'SELECT 1');

PREPARE s FROM @stmt;

EXECUTE s;

DEALLOCATE PREPARE s;

CREATE TABLE IF NOT EXISTS relayme_events (
 id bigint unsigned NOT NULL AUTO_INCREMENT, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 event_id varchar(128) NOT NULL, event_type varchar(32) NOT NULL, payload longtext NOT NULL, message_id bigint unsigned NULL,
 submission_id varchar(128), mail_from varchar(254), smtp_message_id varchar(255), recipient varchar(254), status varchar(16), smtp_code int,
 enhanced_code varchar(32), diagnostic text, occurred_at datetime(3),
 PRIMARY KEY(id), UNIQUE KEY idx_relayme_events_event_id(event_id), KEY idx_relayme_events_message_id(message_id),
 KEY idx_relayme_events_submission_id(submission_id), KEY idx_relayme_events_smtp_message_id(smtp_message_id),
 KEY idx_relayme_events_recipient(recipient), KEY idx_relayme_events_status(status), KEY idx_relayme_events_occurred_at(occurred_at), KEY idx_relayme_events_deleted_at(deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS wholesale_categories (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
 created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
 slug varchar(128) NOT NULL UNIQUE, name_en varchar(180) NOT NULL, name_es varchar(180) DEFAULT '',
 description_en text, description_es text,
 meta_title_en varchar(255) DEFAULT '', meta_title_es varchar(255) DEFAULT '',
 meta_description_en varchar(500) DEFAULT '', meta_description_es varchar(500) DEFAULT '',
 sort_order int DEFAULT 0, status varchar(16) DEFAULT 'active', KEY idx_wholesale_categories_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS wholesale_products (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
 created_at datetime(3) DEFAULT NULL, updated_at datetime(3) DEFAULT NULL, deleted_at datetime(3) DEFAULT NULL,
 category_id bigint unsigned NOT NULL, slug varchar(128) NOT NULL UNIQUE, sku varchar(96) NOT NULL UNIQUE,
 name_en varchar(180) NOT NULL, name_es varchar(180) DEFAULT '', summary_en varchar(500) DEFAULT '', summary_es varchar(500) DEFAULT '',
 description_en longtext, description_es longtext,
 meta_title_en varchar(255) DEFAULT '', meta_title_es varchar(255) DEFAULT '',
 meta_description_en varchar(500) DEFAULT '', meta_description_es varchar(500) DEFAULT '',
 image_url varchar(500) DEFAULT '', image_alt_en varchar(255) DEFAULT '', image_alt_es varchar(255) DEFAULT '',
 moq int NOT NULL DEFAULT 1, unit varchar(32) DEFAULT 'piece', currency char(3) DEFAULT 'EUR', unit_price decimal(12,2) DEFAULT 0,
 price_tiers text, lead_time_days int DEFAULT 0, packaging varchar(255) DEFAULT '', incoterm varchar(16) DEFAULT '',
 origin_country varchar(64) DEFAULT '', material varchar(255) DEFAULT '', dimensions varchar(255) DEFAULT '', weight_kg decimal(10,3) DEFAULT 0,
 sort_order int DEFAULT 0, status varchar(16) DEFAULT 'draft',
 KEY idx_wholesale_products_category_id (category_id), KEY idx_wholesale_products_deleted_at (deleted_at),
 CONSTRAINT fk_wholesale_category FOREIGN KEY (category_id) REFERENCES wholesale_categories(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

SET @starpleats_product_menu := (SELECT id FROM permissions WHERE code='menu:product' LIMIT 1);

UPDATE permissions SET status='disabled', updated_at=NOW(3)
 WHERE code LIKE 'menu:product:%' AND code NOT IN ('menu:wholesale:categories','menu:wholesale:products');

INSERT INTO permissions (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:wholesale:categories','商品类目','menu',@starpleats_product_menu,'/product/categories','','',10,'active'
WHERE @starpleats_product_menu IS NOT NULL AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:wholesale:categories');

INSERT INTO permissions (created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:wholesale:products','商品','menu',@starpleats_product_menu,'/product/products','','',20,'active'
WHERE @starpleats_product_menu IS NOT NULL AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:wholesale:products');

INSERT IGNORE INTO role_permissions (role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.code IN ('menu:wholesale:categories','menu:wholesale:products')
WHERE r.code='admin';

INSERT INTO admin_settings (created_at,updated_at,`key`,`value`,is_secret,group_name)
VALUES (NOW(3),NOW(3),'i18n.languages','{"languages":[{"code":"en","name":"English","native_name":"English","enabled":true,"is_default":true,"sort_order":10},{"code":"es","name":"Spanish","native_name":"Español","enabled":true,"is_default":false,"sort_order":20}]}',0,'i18n')
ON DUPLICATE KEY UPDATE `value`=VALUES(`value`),updated_at=NOW(3);

-- Retire the removed live quotes feature and its account-specific binding.
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code='menu:live-quotes');

DELETE FROM permissions WHERE code='menu:live-quotes';
DELETE FROM admin_settings WHERE group_name='live_quote_email';

DROP TABLE IF EXISTS live_quote_deliveries;
DROP TABLE IF EXISTS live_quote_broadcasts;
DROP TABLE IF EXISTS live_quotes;

SET @users_salesperson_id_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'salesperson_id'
);
SET @users_salesperson_id_sql := IF(
  @users_salesperson_id_exists > 0,
  'ALTER TABLE users DROP COLUMN salesperson_id',
  'SELECT 1'
);
PREPARE users_salesperson_id_stmt FROM @users_salesperson_id_sql;
EXECUTE users_salesperson_id_stmt;
DEALLOCATE PREPARE users_salesperson_id_stmt;

DELETE FROM admin_settings WHERE `key`='site.buyback_moq';

-- Retire the former homepage inventory page, scheduled update and settings.
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code='menu:product:homepage-inventory');
DELETE FROM permissions WHERE code='menu:product:homepage-inventory';
DELETE FROM admin_settings WHERE `key` LIKE 'homepage.inventory.%';
DROP TABLE IF EXISTS homepage_inventory_items;

-- The wholesale catalogue replaces the former phone product catalogue and its
-- source-specific import. Remove obsolete permissions before deleting its data.
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'menu:product:%');
DELETE FROM permissions WHERE code LIKE 'menu:product:%';

DROP TABLE IF EXISTS crawler_run_events;
DROP TABLE IF EXISTS crawler_images;
DROP TABLE IF EXISTS crawler_stock_batches;
DROP TABLE IF EXISTS crawler_skus;
DROP TABLE IF EXISTS crawler_runs;
DROP TABLE IF EXISTS price_snapshots;

DROP TABLE IF EXISTS product_sku_option_values;
DROP TABLE IF EXISTS product_sku_images;
DROP TABLE IF EXISTS product_skus;
DROP TABLE IF EXISTS product_attribute_assignments;
DROP TABLE IF EXISTS product_attribute_value_descriptions;
DROP TABLE IF EXISTS product_attribute_values;
DROP TABLE IF EXISTS product_attribute_descriptions;
DROP TABLE IF EXISTS product_attributes;
DROP TABLE IF EXISTS product_option_value_assignments;
DROP TABLE IF EXISTS product_option_assignments;
DROP TABLE IF EXISTS product_option_value_descriptions;
DROP TABLE IF EXISTS product_option_values;
DROP TABLE IF EXISTS product_option_descriptions;
DROP TABLE IF EXISTS product_options;
DROP TABLE IF EXISTS product_faq_descriptions;
DROP TABLE IF EXISTS product_faqs;
DROP TABLE IF EXISTS product_images;
DROP TABLE IF EXISTS product_descriptions;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS product_series_descriptions;
DROP TABLE IF EXISTS product_series;

-- Generic catalogue. Legacy wholesale tables are retained as migration backups.
CREATE TABLE IF NOT EXISTS catalog_categories (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 slug varchar(128) NOT NULL, parent_id bigint unsigned NULL, image_url varchar(500) NOT NULL DEFAULT '', pinned tinyint(1) NOT NULL DEFAULT 0,
 sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
 UNIQUE KEY uq_catalog_categories_slug(slug), KEY idx_catalog_categories_parent(parent_id), KEY idx_catalog_categories_order(pinned,sort_order,id), KEY idx_catalog_categories_deleted(deleted_at),
 CONSTRAINT fk_catalog_category_parent FOREIGN KEY(parent_id) REFERENCES catalog_categories(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_category_translations (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 category_id bigint unsigned NOT NULL, locale char(2) NOT NULL, name varchar(180) NOT NULL, description text,
 meta_title varchar(255) NOT NULL DEFAULT '', meta_description varchar(500) NOT NULL DEFAULT '', image_alt varchar(255) NOT NULL DEFAULT '',
 UNIQUE KEY uq_catalog_category_locale(category_id,locale), KEY idx_catalog_category_translations_deleted(deleted_at),
 CONSTRAINT fk_catalog_category_translation FOREIGN KEY(category_id) REFERENCES catalog_categories(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_products (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 category_id bigint unsigned NOT NULL, slug varchar(128) NOT NULL, sku varchar(96) NOT NULL,
 primary_image_id bigint unsigned NULL, moq int NULL, unit varchar(32) NOT NULL DEFAULT 'piece', unit_price decimal(12,2) NULL,
 pinned tinyint(1) NOT NULL DEFAULT 0, sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'draft',
 UNIQUE KEY uq_catalog_products_slug(slug), UNIQUE KEY uq_catalog_products_sku(sku), KEY idx_catalog_products_category(category_id),
 KEY idx_catalog_products_order(pinned,sort_order,id), KEY idx_catalog_products_primary_image_owner(id,primary_image_id), KEY idx_catalog_products_deleted(deleted_at),
 CONSTRAINT fk_catalog_product_category FOREIGN KEY(category_id) REFERENCES catalog_categories(id),
 CONSTRAINT chk_catalog_product_moq CHECK(moq IS NULL OR moq >= 1),
 CONSTRAINT chk_catalog_product_price CHECK(unit_price IS NULL OR unit_price >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_product_translations (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 product_id bigint unsigned NOT NULL, locale char(2) NOT NULL, name varchar(180) NOT NULL, summary varchar(500) NOT NULL DEFAULT '',
 description longtext, meta_title varchar(255) NOT NULL DEFAULT '', meta_description varchar(500) NOT NULL DEFAULT '',
 UNIQUE KEY uq_catalog_product_locale(product_id,locale), KEY idx_catalog_product_translations_deleted(deleted_at),
 CONSTRAINT fk_catalog_product_translation FOREIGN KEY(product_id) REFERENCES catalog_products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_product_images (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 product_id bigint unsigned NOT NULL, url varchar(500) NOT NULL, sort_order int NOT NULL DEFAULT 0,
 KEY idx_catalog_product_images_order(product_id,sort_order,id), KEY idx_catalog_product_images_deleted(deleted_at),
 UNIQUE KEY uq_catalog_product_image_owner(product_id,id),
 CONSTRAINT fk_catalog_product_image FOREIGN KEY(product_id) REFERENCES catalog_products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
ALTER TABLE catalog_products ADD CONSTRAINT fk_catalog_product_primary_image_owner
 FOREIGN KEY(id,primary_image_id) REFERENCES catalog_product_images(product_id,id);
CREATE TABLE IF NOT EXISTS catalog_product_image_translations (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 image_id bigint unsigned NOT NULL, locale char(2) NOT NULL, alt varchar(255) NOT NULL DEFAULT '',
 UNIQUE KEY uq_catalog_product_image_locale(image_id,locale), KEY idx_catalog_product_image_translations_deleted(deleted_at),
 CONSTRAINT fk_catalog_product_image_translation FOREIGN KEY(image_id) REFERENCES catalog_product_images(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_attributes (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 code varchar(96) NOT NULL, sort_order int NOT NULL DEFAULT 0, status varchar(16) NOT NULL DEFAULT 'active',
 UNIQUE KEY uq_catalog_attribute_code(code), KEY idx_catalog_attributes_order(sort_order,id), KEY idx_catalog_attributes_deleted(deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_attribute_translations (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 attribute_id bigint unsigned NOT NULL, locale char(2) NOT NULL, name varchar(180) NOT NULL,
 UNIQUE KEY uq_catalog_attribute_locale(attribute_id,locale), KEY idx_catalog_attribute_translations_deleted(deleted_at),
 CONSTRAINT fk_catalog_attribute_translation FOREIGN KEY(attribute_id) REFERENCES catalog_attributes(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_attribute_values (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 attribute_id bigint unsigned NOT NULL, code varchar(96) NOT NULL, sort_order int NOT NULL DEFAULT 0,
 UNIQUE KEY uq_catalog_attribute_value_code(attribute_id,code), UNIQUE KEY uq_catalog_attribute_value_owner(attribute_id,id),
 KEY idx_catalog_attribute_values_order(attribute_id,sort_order,id), KEY idx_catalog_attribute_values_deleted(deleted_at),
 CONSTRAINT fk_catalog_attribute_value FOREIGN KEY(attribute_id) REFERENCES catalog_attributes(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_attribute_value_translations (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 value_id bigint unsigned NOT NULL, locale char(2) NOT NULL, label varchar(180) NOT NULL,
 UNIQUE KEY uq_catalog_attribute_value_locale(value_id,locale), KEY idx_catalog_attribute_value_translations_deleted(deleted_at),
 CONSTRAINT fk_catalog_attribute_value_translation FOREIGN KEY(value_id) REFERENCES catalog_attribute_values(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS catalog_product_attribute_values (
 id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at datetime(3), updated_at datetime(3), deleted_at datetime(3),
 product_id bigint unsigned NOT NULL, attribute_id bigint unsigned NOT NULL, value_id bigint unsigned NOT NULL,
 sort_order int NOT NULL DEFAULT 0, UNIQUE KEY uq_catalog_product_attribute_value(product_id,attribute_id,value_id),
 KEY idx_catalog_product_attribute_order(product_id,sort_order,id), KEY idx_catalog_product_attribute_value_owner(attribute_id,value_id),
 KEY idx_catalog_product_attribute_deleted(deleted_at),
 CONSTRAINT fk_catalog_product_attribute_product FOREIGN KEY(product_id) REFERENCES catalog_products(id) ON DELETE CASCADE,
 CONSTRAINT fk_catalog_product_attribute_value FOREIGN KEY(attribute_id,value_id) REFERENCES catalog_attribute_values(attribute_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT IGNORE INTO catalog_categories(id,created_at,updated_at,deleted_at,slug,pinned,sort_order,status)
SELECT id,created_at,updated_at,deleted_at,slug,0,COALESCE(sort_order,0),COALESCE(status,'active') FROM wholesale_categories;
INSERT IGNORE INTO catalog_category_translations(category_id,locale,name,description,meta_title,meta_description)
SELECT id,'en',name_en,description_en,COALESCE(meta_title_en,''),COALESCE(meta_description_en,'') FROM wholesale_categories;
INSERT IGNORE INTO catalog_category_translations(category_id,locale,name,description,meta_title,meta_description)
SELECT id,'es',name_es,description_es,COALESCE(meta_title_es,''),COALESCE(meta_description_es,'') FROM wholesale_categories WHERE TRIM(name_es)<>'';
INSERT IGNORE INTO catalog_products(id,created_at,updated_at,deleted_at,category_id,slug,sku,moq,unit,unit_price,pinned,sort_order,status)
SELECT id,created_at,updated_at,deleted_at,category_id,slug,sku,moq,COALESCE(NULLIF(unit,''),'piece'),
 CASE WHEN currency='USD' AND unit_price>0 THEN unit_price ELSE NULL END,0,COALESCE(sort_order,0),
 CASE WHEN TRIM(COALESCE(name_en,''))='' OR TRIM(COALESCE(summary_en,''))='' OR TRIM(COALESCE(image_url,''))='' THEN 'draft' ELSE COALESCE(status,'draft') END FROM wholesale_products;
INSERT IGNORE INTO catalog_product_translations(product_id,locale,name,summary,description,meta_title,meta_description)
SELECT id,'en',name_en,COALESCE(summary_en,''),description_en,COALESCE(meta_title_en,''),COALESCE(meta_description_en,'') FROM wholesale_products;
INSERT IGNORE INTO catalog_product_translations(product_id,locale,name,summary,description,meta_title,meta_description)
SELECT id,'es',name_es,COALESCE(summary_es,''),description_es,COALESCE(meta_title_es,''),COALESCE(meta_description_es,'') FROM wholesale_products WHERE TRIM(name_es)<>'';
INSERT INTO catalog_product_images(product_id,url,sort_order)
SELECT p.id,p.image_url,0 FROM wholesale_products p
WHERE TRIM(p.image_url)<>'' AND NOT EXISTS (SELECT 1 FROM catalog_product_images i WHERE i.product_id=p.id AND i.url=p.image_url);
UPDATE catalog_products p JOIN wholesale_products old ON old.id=p.id
JOIN catalog_product_images i ON i.product_id=p.id AND i.url=old.image_url
SET p.primary_image_id=i.id WHERE p.primary_image_id IS NULL;
INSERT IGNORE INTO catalog_product_image_translations(image_id,locale,alt)
SELECT i.id,'en',COALESCE(old.image_alt_en,'') FROM catalog_product_images i JOIN wholesale_products old ON old.id=i.product_id
WHERE i.url=old.image_url;
INSERT IGNORE INTO catalog_product_image_translations(image_id,locale,alt)
SELECT i.id,'es',COALESCE(old.image_alt_es,'') FROM catalog_product_images i JOIN wholesale_products old ON old.id=i.product_id
WHERE TRIM(old.image_alt_es)<>'' AND i.url=old.image_url;

INSERT INTO admin_settings(created_at,updated_at,`key`,`value`,is_secret,group_name)
VALUES(NOW(3),NOW(3),'site.currency','USD',0,'site') ON DUPLICATE KEY UPDATE `key`=VALUES(`key`);

RENAME TABLE wholesale_products TO legacy_wholesale_products, wholesale_categories TO legacy_wholesale_categories;

-- Keep role grants while moving management permissions to the generic catalogue.
UPDATE permissions SET code='menu:catalog:categories',updated_at=NOW(3)
WHERE code='menu:wholesale:categories'
  AND NOT EXISTS (SELECT 1 FROM (SELECT id FROM permissions WHERE code='menu:catalog:categories') AS existing_catalog_category);
UPDATE permissions SET code='menu:catalog:products',updated_at=NOW(3)
WHERE code='menu:wholesale:products'
  AND NOT EXISTS (SELECT 1 FROM (SELECT id FROM permissions WHERE code='menu:catalog:products') AS existing_catalog_product);
INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT rp.role_id,new_permission.id FROM role_permissions rp
JOIN permissions old_permission ON old_permission.id=rp.permission_id
JOIN permissions new_permission ON new_permission.code=REPLACE(old_permission.code,'menu:wholesale:','menu:catalog:')
WHERE old_permission.code IN ('menu:wholesale:categories','menu:wholesale:products');
DELETE FROM role_permissions WHERE permission_id IN
 (SELECT id FROM permissions WHERE code IN ('menu:wholesale:categories','menu:wholesale:products'));
DELETE FROM permissions WHERE code IN ('menu:wholesale:categories','menu:wholesale:products');

-- Product parameters have their own page and permission under Product.
UPDATE permissions SET code='menu:catalog:attributes',updated_at=NOW(3)
WHERE code='menu:product:attributes'
  AND NOT EXISTS (SELECT 1 FROM (SELECT id FROM permissions WHERE code='menu:catalog:attributes') AS existing_catalog_attribute);
INSERT INTO permissions(created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:catalog:attributes','产品参数','menu',parent.id,'/product/attributes','','',30,'active'
FROM permissions parent
WHERE parent.code='menu:product' AND parent.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM permissions WHERE code='menu:catalog:attributes' AND deleted_at IS NULL);
UPDATE permissions attribute_permission
JOIN permissions parent ON parent.code='menu:product' AND parent.deleted_at IS NULL
SET attribute_permission.name='产品参数',attribute_permission.type='menu',
    attribute_permission.parent_id=parent.id,attribute_permission.path='/product/attributes',
    attribute_permission.sort_order=30,attribute_permission.status='active',attribute_permission.updated_at=NOW(3)
WHERE attribute_permission.code='menu:catalog:attributes' AND attribute_permission.deleted_at IS NULL;
INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT grant_product.role_id,attribute_permission.id
FROM role_permissions grant_product
JOIN permissions product_permission ON product_permission.id=grant_product.permission_id
JOIN permissions attribute_permission ON attribute_permission.code='menu:catalog:attributes' AND attribute_permission.deleted_at IS NULL
WHERE product_permission.code='menu:catalog:products' AND product_permission.deleted_at IS NULL;
INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT admin_role.id,attribute_permission.id
FROM roles admin_role
JOIN permissions attribute_permission ON attribute_permission.code='menu:catalog:attributes' AND attribute_permission.deleted_at IS NULL
WHERE admin_role.code='admin' AND admin_role.deleted_at IS NULL;

-- Catalogue parameters may be global (NULL category_id) or category-specific.
-- Existing parameters remain global. Category-specific parameters may reuse
-- a code with independent values in another category.
ALTER TABLE catalog_attributes
 ADD COLUMN category_id bigint unsigned NULL AFTER id,
 ADD COLUMN global_code varchar(96) GENERATED ALWAYS AS (CASE WHEN category_id IS NULL THEN code ELSE NULL END) STORED,
 DROP INDEX uq_catalog_attribute_code,
 ADD UNIQUE KEY uq_catalog_attribute_category_code(category_id,code),
 ADD UNIQUE KEY uq_catalog_attribute_global_code(global_code),
 ADD KEY idx_catalog_attribute_category(category_id),
 ADD CONSTRAINT fk_catalog_attribute_category FOREIGN KEY(category_id) REFERENCES catalog_categories(id);

-- Restore citation-monitor tables on installations that predate the base SEO schema.
-- These definitions match schema-base.sql; server startup never creates tables.
CREATE TABLE IF NOT EXISTS seo_citation_monitors (
  id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at datetime(3) NULL, updated_at datetime(3) NULL, deleted_at datetime(3) NULL,
  monitor_name varchar(64) NOT NULL, brand_name varchar(64) NOT NULL,
  provider varchar(16) NOT NULL DEFAULT 'chatgpt', query_text text NOT NULL,
  interval_minutes bigint NULL DEFAULT 1440, enabled tinyint(1) NULL DEFAULT 1,
  last_run_at bigint NULL,
  KEY idx_seo_citation_monitors_created_at(created_at),
  KEY idx_seo_citation_monitors_deleted_at(deleted_at)
) ENGINE=MyISAM DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS seo_citation_runs (
  id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at datetime(3) NULL, updated_at datetime(3) NULL, deleted_at datetime(3) NULL,
  monitor_id bigint unsigned NOT NULL, provider varchar(16) NULL, model varchar(64) NULL,
  prompt_text text NULL, answer_text longtext NULL,
  status varchar(16) NULL DEFAULT 'running', brand_mentioned tinyint(1) NULL DEFAULT 0,
  citation_count bigint NULL DEFAULT 0, started_at bigint NULL, finished_at bigint NULL,
  error_message text NULL,
  KEY idx_seo_citation_runs_created_at(created_at),
  KEY idx_seo_citation_runs_deleted_at(deleted_at),
  KEY idx_seo_citation_runs_monitor_id(monitor_id),
  KEY idx_seo_citation_runs_started_at(started_at)
) ENGINE=MyISAM DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

CREATE TABLE IF NOT EXISTS seo_citation_evidences (
  id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at datetime(3) NULL, updated_at datetime(3) NULL, deleted_at datetime(3) NULL,
  run_id bigint unsigned NOT NULL, source_url varchar(512) NULL, source_title varchar(512) NULL,
  KEY idx_seo_citation_evidences_created_at(created_at),
  KEY idx_seo_citation_evidences_deleted_at(deleted_at),
  KEY idx_seo_citation_evidences_run_id(run_id),
  KEY idx_seo_citation_evidences_source_url(source_url(191))
) ENGINE=MyISAM DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- Public page URL overrides. Generated page paths are independent of the fixed sitemap index URL.
CREATE TABLE IF NOT EXISTS page_path_overrides (
  id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at datetime(3) NULL, updated_at datetime(3) NULL, deleted_at datetime(3) NULL,
  kind varchar(16) NOT NULL, entity_id bigint unsigned NOT NULL, locale char(2) NOT NULL, path varchar(255) NOT NULL,
  UNIQUE KEY uq_page_path_target(kind,entity_id,locale),
  UNIQUE KEY uq_page_path_path(path),
  KEY idx_page_path_overrides_deleted_at(deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO permissions(created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:content:page-paths','专页路径管理','menu',parent.id,'/content/page-paths','','',25,'active'
FROM permissions parent WHERE parent.code='menu:content' AND parent.deleted_at IS NULL
AND NOT EXISTS(SELECT 1 FROM permissions WHERE code='menu:content:page-paths');
UPDATE permissions child JOIN permissions parent ON parent.code='menu:content' AND parent.deleted_at IS NULL
SET child.deleted_at=NULL,child.parent_id=parent.id,child.name='专页路径管理',child.path='/content/page-paths',child.sort_order=25,child.status='active',child.updated_at=NOW(3)
WHERE child.code='menu:content:page-paths';
INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT roles.id,permissions.id FROM roles JOIN permissions ON permissions.code='menu:content:page-paths' AND permissions.deleted_at IS NULL
WHERE roles.code='admin' AND roles.deleted_at IS NULL;

-- Editable About page content, imported separately by scripts/import_reference_about.py.
INSERT INTO permissions(created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:content:page','About 页面','menu',parent.id,'/content/page','','',28,'active'
FROM permissions parent WHERE parent.code='menu:content' AND parent.deleted_at IS NULL
AND NOT EXISTS(SELECT 1 FROM permissions WHERE code='menu:content:page');
UPDATE permissions child JOIN permissions parent ON parent.code='menu:content' AND parent.deleted_at IS NULL
SET child.deleted_at=NULL,child.parent_id=parent.id,child.name='About 页面',child.path='/content/page',child.sort_order=28,child.status='active',child.updated_at=NOW(3)
WHERE child.code='menu:content:page';
INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT roles.id,permissions.id FROM roles JOIN permissions ON permissions.code='menu:content:page' AND permissions.deleted_at IS NULL
WHERE roles.code='admin' AND roles.deleted_at IS NULL;

-- Hide legacy clothing categories that are outside the current Starpleats catalogue.
UPDATE catalog_categories category
JOIN catalog_category_translations translation
  ON translation.category_id=category.id AND translation.locale='en'
SET category.status='disabled',category.updated_at=NOW(3)
WHERE category.deleted_at IS NULL
  AND LOWER(TRIM(translation.name)) IN ('suit','accessories','tops','trousers','skirts');

-- Keep the inherited phone sample catalogue out of the public fashion site.
-- Apply this data cleanup manually with the other update.sql changes.
UPDATE catalog_categories category
JOIN catalog_category_translations translation
  ON translation.category_id=category.id AND translation.locale='en'
SET category.status='disabled',category.updated_at=NOW(3)
WHERE category.deleted_at IS NULL
  AND (LOWER(category.slug) LIKE 'iphone-%' OR LOWER(translation.name) LIKE 'iphone%');

UPDATE catalog_products product
LEFT JOIN catalog_product_translations translation
  ON translation.product_id=product.id AND translation.locale='en'
SET product.status='disabled',product.updated_at=NOW(3)
WHERE product.deleted_at IS NULL
  AND (LOWER(product.slug) LIKE 'iphone-%' OR LOWER(COALESCE(translation.name,'')) LIKE 'iphone%');

-- Store and publish the default salesperson's office address.
SET @salespeople_address_exists := (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='salespeople' AND column_name='address'
);
SET @salespeople_address_sql := IF(
  @salespeople_address_exists=0,
  'ALTER TABLE salespeople ADD COLUMN address varchar(500) DEFAULT NULL AFTER email',
  'SELECT 1'
);
PREPARE salespeople_address_stmt FROM @salespeople_address_sql;
EXECUTE salespeople_address_stmt;
DEALLOCATE PREPARE salespeople_address_stmt;

UPDATE salespeople
SET is_default=0,updated_at=NOW(3)
WHERE is_default=1 AND email<>'starla.ye@starlapleats.com';
UPDATE salespeople
SET name='Starla',position='',phone='+86-15360579897',whats_app='86-15360579897',
    address='No. 107, Building 1, Vanke Jinyu Tixiang Phase I, Pingshan Street, Pingshan District, Shenzhen',
    enabled=1,is_default=1,sort_order=0,updated_at=NOW(3),deleted_at=NULL
WHERE email='starla.ye@starlapleats.com';
INSERT INTO salespeople(created_at,updated_at,deleted_at,name,position,phone,whats_app,email,address,avatar,languages,enabled,is_default,sort_order,remark)
SELECT NOW(3),NOW(3),NULL,'Starla','', '+86-15360579897','86-15360579897',
       'starla.ye@starlapleats.com',
       'No. 107, Building 1, Vanke Jinyu Tixiang Phase I, Pingshan Street, Pingshan District, Shenzhen',
       '',NULL,1,1,0,''
WHERE NOT EXISTS (SELECT 1 FROM salespeople WHERE email='starla.ye@starlapleats.com');

-- Email management: Relayme sending, delivery tracking and IMAP certificate pinning.
SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='site_mailboxes' AND COLUMN_NAME='relayme_api_url')=0,
 'ALTER TABLE site_mailboxes ADD COLUMN relayme_api_url varchar(500) NOT NULL DEFAULT ''''', 'SELECT 1');
PREPARE s FROM @stmt; EXECUTE s; DEALLOCATE PREPARE s;
SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='marketing_deliveries' AND COLUMN_NAME='submission_id')=0,
 'ALTER TABLE marketing_deliveries ADD COLUMN submission_id varchar(128) NOT NULL DEFAULT '''', ADD KEY idx_marketing_deliveries_submission_id(submission_id)', 'SELECT 1');
PREPARE s FROM @stmt; EXECUTE s; DEALLOCATE PREPARE s;
SET @stmt := IF((SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='site_mailboxes' AND COLUMN_NAME='imap_cert_sha256')=0,
 'ALTER TABLE site_mailboxes ADD COLUMN imap_cert_sha256 varchar(64) NOT NULL DEFAULT ''''', 'SELECT 1');
PREPARE s FROM @stmt; EXECUTE s; DEALLOCATE PREPARE s;

-- Form security settings. The mode defaults to off when the setting is absent.
INSERT INTO permissions(created_at,updated_at,deleted_at,code,name,type,parent_id,path,icon,method,sort_order,status)
SELECT NOW(3),NOW(3),NULL,'menu:system:security','安全设置','menu',parent.id,'/system/security','safety','',95,'active'
FROM permissions parent WHERE parent.code='menu:system' AND parent.deleted_at IS NULL
AND NOT EXISTS(SELECT 1 FROM permissions WHERE code='menu:system:security');
UPDATE permissions child JOIN permissions parent ON parent.code='menu:system' AND parent.deleted_at IS NULL
SET child.deleted_at=NULL,child.parent_id=parent.id,child.name='安全设置',child.path='/system/security',child.icon='safety',child.sort_order=95,child.status='active',child.updated_at=NOW(3)
WHERE child.code='menu:system:security';
INSERT IGNORE INTO role_permissions(role_id,permission_id)
SELECT roles.id,permissions.id FROM roles JOIN permissions ON permissions.code='menu:system:security' AND permissions.deleted_at IS NULL
WHERE roles.code='admin' AND roles.deleted_at IS NULL;

-- Gallery visibility is opt-in. Preserve existing choices when this SQL is rerun.
INSERT INTO admin_settings(created_at,updated_at,`key`,`value`,is_secret,group_name)
SELECT NOW(3),NOW(3),'homepage.gallery.images_enabled','false',0,'site'
WHERE NOT EXISTS (SELECT 1 FROM admin_settings WHERE `key`='homepage.gallery.images_enabled');
INSERT INTO admin_settings(created_at,updated_at,`key`,`value`,is_secret,group_name)
SELECT NOW(3),NOW(3),'homepage.gallery.videos_enabled','false',0,'site'
WHERE NOT EXISTS (SELECT 1 FROM admin_settings WHERE `key`='homepage.gallery.videos_enabled');

-- Homepage metrics: multilingual values and labels; never overwrite saved configuration.
INSERT INTO admin_settings(created_at,updated_at,`key`,`value`,is_secret,group_name)
SELECT NOW(3),NOW(3),'homepage.metrics','[{"icon":"experience","translations":[{"locale":"en","value":"10+","label":"Years of experience"},{"locale":"es","value":"10+","label":"Años de experiencia"}]},{"icon":"brands","translations":[{"locale":"en","value":"100+","label":"Cooperative brands"},{"locale":"es","value":"100+","label":"Marcas colaboradoras"}]},{"icon":"staff","translations":[{"locale":"en","value":"86+","label":"Happy staff"},{"locale":"es","value":"86+","label":"Empleados satisfechos"}]},{"icon":"machines","translations":[{"locale":"en","value":"95+","label":"Advanced machines"},{"locale":"es","value":"95+","label":"Máquinas avanzadas"}]},{"icon":"output","translations":[{"locale":"en","value":"1,000,000+","label":"Annual Output"},{"locale":"es","value":"1,000,000+","label":"Producción anual"}]}]',0,'site'
WHERE NOT EXISTS (SELECT 1 FROM admin_settings WHERE `key`='homepage.metrics');

-- Add MOQ immediately after experience, preserving existing metric values and order.
UPDATE admin_settings
SET `value`=JSON_ARRAY_INSERT(
    `value`,
    CONCAT('$[', CAST(SUBSTRING_INDEX(SUBSTRING_INDEX(
      JSON_UNQUOTE(JSON_SEARCH(`value`, 'one', 'experience', NULL, '$[*].icon')),
      ']', 1), '[', -1) AS UNSIGNED) + 1, ']'),
    JSON_OBJECT('icon', 'moq', 'translations', JSON_ARRAY(
      JSON_OBJECT('locale', 'en', 'value', '30', 'label', 'MOQ'),
      JSON_OBJECT('locale', 'es', 'value', '30', 'label', 'Pedido mínimo')
    ))
  ), updated_at=NOW(3)
WHERE `key`='homepage.metrics'
  AND JSON_SEARCH(`value`, 'one', 'experience', NULL, '$[*].icon') IS NOT NULL
  AND JSON_SEARCH(`value`, 'one', 'moq', NULL, '$[*].icon') IS NULL
  AND JSON_LENGTH(`value`) < 6;


-- Starpleats legal documents: English baseline and matching Spanish translations.
-- Keep existing editorial content intact on repeated updates.
INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x656e USING utf8mb4), CONVERT(0x707269766163792d706f6c696379 USING utf8mb4), CONVERT(0x5072697661637920506f6c696379 USING utf8mb4), CONVERT(0x486f772053746172706c656174732075736573206c6f672066696c65732c20636f6f6b69657320616e642074686972642d7061727479206164766572746973696e6720746563686e6f6c6f676965732c20616e6420686f772076697369746f72732063616e206d616e61676520636f6f6b696520707265666572656e6365732e USING utf8mb4), CONVERT(0x3c703e4174207777772e73746172706c656174732e636f6d207468652070726976616379206f66206f75722076697369746f7273206973206f662065787472656d6520696d706f7274616e636520746f2075732e2054686973207072697661637920706f6c69637920646f63756d656e74206f75746c696e657320746865207479706573206f6620706572736f6e616c20696e666f726d6174696f6e20697320726563656976656420616e6420636f6c6c6563746564206279207777772e73746172706c656174732e636f6d20616e6420686f7720697420697320757365642e3c2f703e0a3c68323e4c6f672046696c65733c2f68323e0a3c703e4c696b65206d616e79206f74686572205765622073697465732c203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e206d616b657320757365206f66206c6f672066696c65732e2054686520696e666f726d6174696f6e20696e7369646520746865206c6f672066696c657320696e636c7564657320696e7465726e65742070726f746f636f6c2028495029206164647265737365732c2074797065206f662062726f777365722c20496e7465726e657420536572766963652050726f76696465722028495350292c20646174652f74696d65207374616d702c20726566657272696e672f657869742070616765732c20616e64206e756d626572206f6620636c69636b7320746f20616e616c797a65207472656e64732c2061646d696e69737465722074686520736974652c20747261636b20757365722773206d6f76656d656e742061726f756e642074686520736974652c20616e64206761746865722064656d6f6772617068696320696e666f726d6174696f6e2e204950206164647265737365732c20616e64206f74686572207375636820696e666f726d6174696f6e20617265206e6f74206c696e6b656420746f20616e7920696e666f726d6174696f6e207468617420697320706572736f6e616c6c79206964656e7469666961626c652e3c2f703e0a3c68323e436f6f6b69657320616e642057656220426561636f6e733c2f68323e0a3c703e3c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e20646f65732075736520636f6f6b69657320746f2073746f726520696e666f726d6174696f6e2061626f75742076697369746f727320707265666572656e6365732c207265636f726420757365722d737065636966696320696e666f726d6174696f6e206f6e20776869636820706167657320746865207573657220616363657373206f722076697369742c20637573746f6d697a6520576562207061676520636f6e74656e74206261736564206f6e2076697369746f72732062726f777365722074797065206f72206f7468657220696e666f726d6174696f6e2074686174207468652076697369746f722073656e6473207669612074686569722062726f777365722e3c2f703e0a3c68323e446f75626c65436c69636b204441525420436f6f6b69653c2f68323e0a3c756c3e0a3c6c693e476f6f676c652c20617320612074686972642070617274792076656e646f722c207573657320636f6f6b69657320746f20736572766520616473206f6e203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e2e3c2f6c693e0a3c6c693e476f6f676c65277320757365206f6620746865204441525420636f6f6b696520656e61626c657320697420746f2073657276652061647320746f207573657273206261736564206f6e20746865697220766973697420746f203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e20616e64206f74686572207369746573206f6e2074686520496e7465726e65742e3c2f6c693e0a3c6c693e5573657273206d6179206f7074206f7574206f662074686520757365206f6620746865204441525420636f6f6b6965206279207669736974696e672074686520476f6f676c6520616420616e6420636f6e74656e74206e6574776f726b207072697661637920706f6c6963792061742074686520666f6c6c6f77696e672055524c202d203c6120687265663d2268747470733a2f2f7777772e676f6f676c652e636f6d2f706f6c69636965732f707269766163792f223e68747470733a2f2f7777772e676f6f676c652e636f6d2f706f6c69636965732f707269766163792f3c2f613e2e3c2f6c693e0a3c2f756c3e0a3c703e54686573652074686972642d70617274792061642073657276657273206f72206164206e6574776f726b732075736520746563686e6f6c6f677920746f20746865206164766572746973656d656e747320616e64206c696e6b73207468617420617070656172206f6e203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e2073656e64206469726563746c7920746f20796f75722062726f77736572732e2054686579206175746f6d61746963616c6c79207265636569766520796f75722049502061646472657373207768656e2074686973206f63637572732e204f7468657220746563686e6f6c6f676965732028207375636820617320636f6f6b6965732c204a6176615363726970742c206f722057656220426561636f6e732029206d617920616c736f2062652075736564206279207468652074686972642d7061727479206164206e6574776f726b7320746f206d65617375726520746865206566666563746976656e657373206f66207468656972206164766572746973656d656e747320616e64202f206f7220746f20706572736f6e616c697a6520746865206164766572746973696e6720636f6e74656e74207468617420796f75207365652e3c2f703e0a3c703e3c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e20686173206e6f2061636365737320746f206f7220636f6e74726f6c206f76657220746865736520636f6f6b69657320746861742061726520757365642062792074686972642d70617274792061647665727469736572732e3c2f703e0a3c703e596f752073686f756c6420636f6e73756c74207468652072657370656374697665207072697661637920706f6c6963696573206f662074686573652074686972642d7061727479206164207365727665727320666f72206d6f72652064657461696c656420696e666f726d6174696f6e206f6e207468656972207072616374696365732061732077656c6c20617320666f7220696e737472756374696f6e732061626f757420686f7720746f206f70742d6f7574206f66206365727461696e207072616374696365732e203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e2773207072697661637920706f6c69637920646f6573206e6f74206170706c7920746f2c20616e642077652063616e6e6f7420636f6e74726f6c207468652061637469766974696573206f662c2073756368206f74686572206164766572746973657273206f72207765622073697465732e3c2f703e0a3c703e496620796f75207769736820746f2064697361626c6520636f6f6b6965732c20796f75206d617920646f20736f207468726f75676820796f757220696e646976696475616c2062726f77736572206f7074696f6e732e204d6f72652064657461696c656420696e666f726d6174696f6e2061626f757420636f6f6b6965206d616e6167656d656e742077697468207370656369666963207765622062726f77736572732063616e20626520666f756e64206174207468652062726f77736572277320726573706563746976652077656273697465732e3c2f703e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x5072697661637920506f6c696379207c2053746172706c65617473 USING utf8mb4), CONVERT(0x486f772053746172706c656174732075736573206c6f672066696c65732c20636f6f6b69657320616e642074686972642d7061727479206164766572746973696e6720746563686e6f6c6f676965732c20616e6420686f772076697369746f72732063616e206d616e61676520636f6f6b696520707265666572656e6365732e USING utf8mb4), 'published', NOW(), 10
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'en' AND slug = 'privacy-policy');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x6573 USING utf8mb4), CONVERT(0x707269766163792d706f6c696379 USING utf8mb4), CONVERT(0x506f6cc3ad746963612064652070726976616369646164 USING utf8mb4), CONVERT(0x43c3b36d6f207574696c697a612053746172706c65617473206c6f73206172636869766f7320646520726567697374726f2c206c617320636f6f6b6965732079206c6173207465636e6f6c6f67c3ad6173207075626c696369746172696173206465207465726365726f732c20792063c3b36d6f2067657374696f6e61722073757320707265666572656e636961732e USING utf8mb4), CONVERT(0x3c703e456e207777772e73746172706c656174732e636f6d2c206c612070726976616369646164206465206e75657374726f73207669736974616e7465732065732064652073756d6120696d706f7274616e6369612e204573746520646f63756d656e746f206465736372696265206c6f73207469706f7320646520696e666f726d616369c3b36e20706572736f6e616c20717565207265636962652079207265636f70696c61207777772e73746172706c656174732e636f6d20792063c3b36d6f207365207574696c697a612e3c2f703e0a3c68323e4172636869766f7320646520726567697374726f3c2f68323e0a3c703e436f6d6f206d7563686f73206f74726f7320736974696f73207765622c207777772e73746172706c656174732e636f6d207574696c697a61206172636869766f7320646520726567697374726f2e204573746f7320696e636c7579656e20646972656363696f6e65732064652070726f746f636f6c6f20646520496e7465726e657420284950292c207469706f206465206e6176656761646f722c2070726f766565646f7220646520736572766963696f7320646520496e7465726e65742028495350292c206665636861207920686f72612c2070c3a167696e6173206465207265666572656e63696120792064652073616c6964612079206ec3ba6d65726f20646520636c696373207061726120616e616c697a61722074656e64656e636961732c2061646d696e69737472617220656c20736974696f2c20736567756972206c6f73206d6f76696d69656e746f73206465206c6f73207573756172696f732079207265636f70696c617220696e666f726d616369c3b36e2064656d6f6772c3a1666963612e204c617320646972656363696f6e65732049502079206f74726f73206461746f732073696d696c61726573206e6f20657374c3a16e2076696e63756c61646f73206120696e666f726d616369c3b36e20717565207065726d697461206964656e7469666963617220706572736f6e616c6d656e7465206120756e207573756172696f2e3c2f703e0a3c68323e436f6f6b69657320792062616c697a6173207765623c2f68323e0a3c703e7777772e73746172706c656174732e636f6d207574696c697a6120636f6f6b696573207061726120616c6d6163656e617220696e666f726d616369c3b36e20736f627265206c617320707265666572656e63696173206465206c6f73207669736974616e7465732c2072656769737472617220696e666f726d616369c3b36e206573706563c3ad666963612064656c207573756172696f20736f627265206c61732070c3a167696e61732071756520636f6e73756c7461206f20766973697461207920706572736f6e616c697a617220656c20636f6e74656e69646f20736567c3ba6e20656c207469706f206465206e6176656761646f722075206f74726120696e666f726d616369c3b36e20656e766961646120706f7220656c207669736974616e746520612074726176c3a973206465207375206e6176656761646f722e3c2f703e0a3c68323e436f6f6b6965204441525420646520446f75626c65436c69636b3c2f68323e0a3c756c3e3c6c693e476f6f676c652c20636f6d6f2070726f766565646f722065787465726e6f2c207574696c697a6120636f6f6b6965732070617261206d6f737472617220616e756e63696f7320656e207777772e73746172706c656174732e636f6d2e3c2f6c693e3c6c693e456c2075736f206465206c6120636f6f6b69652044415254207065726d697465206120476f6f676c65206d6f737472617220616e756e63696f732061206c6f73207573756172696f7320656e2066756e6369c3b36e2064652073757320766973697461732061207777772e73746172706c656174732e636f6d20792061206f74726f7320736974696f7320646520496e7465726e65742e3c2f6c693e3c6c693e4c6f73207573756172696f732070756564656e20696e686162696c6974617220656c2075736f206465206c6120636f6f6b6965204441525420636f6e73756c74616e646f206c6120706f6cc3ad746963612064652070726976616369646164206465206c612072656420646520616e756e63696f73207920636f6e74656e69646f20646520476f6f676c6520656e203c6120687265663d2268747470733a2f2f7777772e676f6f676c652e636f6d2f706f6c69636965732f707269766163792f223e68747470733a2f2f7777772e676f6f676c652e636f6d2f706f6c69636965732f707269766163792f3c2f613e2e3c2f6c693e3c2f756c3e0a3c703e4573746f73207365727669646f726573206f207265646573207075626c696369746172696173206465207465726365726f73207574696c697a616e207465636e6f6c6f67c3ad61207061726120656e7669617220646972656374616d656e74652061207375206e6176656761646f72206c6f7320616e756e63696f73207920656e6c616365732071756520617061726563656e20656e207777772e73746172706c656174732e636f6d2e204375616e646f206573746f207375636564652c207265636962656e206175746f6dc3a1746963616d656e74652073752064697265636369c3b36e2049502e204c6173207265646573207075626c696369746172696173206465207465726365726f732074616d6269c3a96e2070756564656e207574696c697a6172206f74726173207465636e6f6c6f67c3ad61732c20636f6d6f20636f6f6b6965732c204a617661536372697074206f2062616c697a6173207765622c2070617261206d65646972206c612065666963616369612064652073757320616e756e63696f73206f20706572736f6e616c697a617220656c20636f6e74656e69646f207075626c696369746172696f207175652075737465642076652e3c2f703e0a3c703e7777772e73746172706c656174732e636f6d206e6f207469656e652061636365736f206e6920636f6e74726f6c20736f627265206c617320636f6f6b696573207574696c697a6164617320706f7220616e756e6369616e7465732065787465726e6f732e3c2f703e0a3c703e436f6e73756c7465206c617320706f6cc3ad746963617320646520707269766163696461642064652065736f73207365727669646f726573207075626c696369746172696f732070617261206f6274656e657220696e666f726d616369c3b36e206dc3a17320646574616c6c61646120736f62726520737573207072c3a1637469636173206520696e737472756363696f6e65732070617261206578636c75697273652064652064657465726d696e61646173207072c3a16374696361732e204c6120706f6cc3ad746963612064652070726976616369646164206465207777772e73746172706c656174732e636f6d206e6f2073652061706c6963612061206f74726f7320616e756e6369616e746573206f20736974696f73207765622c206375796173206163746976696461646573206e6f20706f64656d6f7320636f6e74726f6c61722e3c2f703e0a3c703e53692064657365612064657361637469766172206c617320636f6f6b6965732c2070756564652068616365726c6f206d656469616e7465206c6173206f7063696f6e6573206465207375206e6176656761646f722e20456e636f6e74726172c3a120696e666f726d616369c3b36e206dc3a17320646574616c6c61646120736f627265206c61206765737469c3b36e20646520636f6f6b6965732064652063616461206e6176656761646f7220656e20737573207265737065637469766f7320736974696f73207765622e3c2f703e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x506f6cc3ad746963612064652070726976616369646164207c2053746172706c65617473 USING utf8mb4), CONVERT(0x43c3b36d6f207574696c697a612053746172706c65617473206c6f73206172636869766f7320646520726567697374726f2c206c617320636f6f6b6965732079206c6173207465636e6f6c6f67c3ad6173207075626c696369746172696173206465207465726365726f732c20792063c3b36d6f2067657374696f6e61722073757320707265666572656e636961732e USING utf8mb4), 'published', NOW(), 10
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'es' AND slug = 'privacy-policy');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x656e USING utf8mb4), CONVERT(0x726566756e642d616e642d72657475726e732d706f6c696379 USING utf8mb4), CONVERT(0x526566756e6420616e642052657475726e7320506f6c696379 USING utf8mb4), CONVERT(0x53746172706c6561747320706f6c696369657320666f722072657475726e732c20726566756e64732c2065786368616e67657320616e642072657475726e207368697070696e672c20696e636c7564696e6720656c69676962696c69747920616e6420636f6e746163742064657461696c732e USING utf8mb4), CONVERT(0x3c68323e4f766572766965773c2f68323e0a3c703e4f757220726566756e6420616e642072657475726e7320706f6c696379206c6173747320333020646179732e20496620333020646179732068617665207061737365642073696e636520796f75722070757263686173652c2077652063616ee2809974206f6666657220796f7520612066756c6c20726566756e64206f722065786368616e67652e3c2f703e0a3c703e546f20626520656c696769626c6520666f7220612072657475726e2c20796f7572206974656d206d75737420626520756e7573656420616e6420696e207468652073616d6520636f6e646974696f6e207468617420796f752072656365697665642069742e204974206d75737420616c736f20626520696e20746865206f726967696e616c207061636b6167696e672e3c2f703e0a3c703e5365766572616c207479706573206f6620676f6f647320617265206578656d70742066726f6d206265696e672072657475726e65642e2050657269736861626c6520676f6f6473207375636820617320666f6f642c20666c6f776572732c206e657773706170657273206f72206d6167617a696e65732063616e6e6f742062652072657475726e65642e20576520616c736f20646f206e6f74206163636570742070726f647563747320746861742061726520696e74696d617465206f722073616e697461727920676f6f64732c2068617a6172646f7573206d6174657269616c732c206f7220666c616d6d61626c65206c697175696473206f722067617365732e3c2f703e0a3c703e4164646974696f6e616c206e6f6e2d72657475726e61626c65206974656d733a3c2f703e0a3c756c3e0a3c6c693e476966742063617264733c2f6c693e0a3c6c693e446f776e6c6f616461626c6520736f6674776172652070726f64756374733c2f6c693e0a3c6c693e536f6d65206865616c746820616e6420706572736f6e616c2063617265206974656d733c2f6c693e0a3c2f756c3e0a3c703e546f20636f6d706c65746520796f75722072657475726e2c207765207265717569726520612072656365697074206f722070726f6f66206f662070757263686173652e3c2f703e0a3c703e506c6561736520646f206e6f742073656e6420796f7572207075726368617365206261636b20746f20746865206d616e7566616374757265722e3c2f703e0a3c703e546865726520617265206365727461696e20736974756174696f6e73207768657265206f6e6c79207061727469616c20726566756e647320617265206772616e7465643a3c2f703e0a3c756c3e0a3c6c693e426f6f6b2077697468206f6276696f7573207369676e73206f66207573653c2f6c693e0a3c6c693e43442c204456442c2056485320746170652c20736f6674776172652c20766964656f2067616d652c20636173736574746520746170652c206f722076696e796c207265636f7264207468617420686173206265656e206f70656e65642e3c2f6c693e0a3c6c693e416e79206974656d206e6f7420696e20697473206f726967696e616c20636f6e646974696f6e2c2069732064616d61676564206f72206d697373696e6720706172747320666f7220726561736f6e73206e6f742064756520746f206f7572206572726f722e3c2f6c693e0a3c6c693e416e79206974656d20746861742069732072657475726e6564206d6f7265207468616e20333020646179732061667465722064656c69766572793c2f6c693e0a3c2f756c3e0a3c68323e526566756e64733c2f68323e0a3c703e4f6e636520796f75722072657475726e20697320726563656976656420616e6420696e737065637465642c2077652077696c6c2073656e6420796f7520616e20656d61696c20746f206e6f7469667920796f752074686174207765206861766520726563656976656420796f75722072657475726e6564206974656d2e2057652077696c6c20616c736f206e6f7469667920796f75206f662074686520617070726f76616c206f722072656a656374696f6e206f6620796f757220726566756e642e3c2f703e0a3c703e496620796f752061726520617070726f7665642c207468656e20796f757220726566756e642077696c6c2062652070726f6365737365642c20616e642061206372656469742077696c6c206175746f6d61746963616c6c79206265206170706c69656420746f20796f7572206372656469742063617264206f72206f726967696e616c206d6574686f64206f66207061796d656e742c2077697468696e2061206365727461696e20616d6f756e74206f6620646179732e3c2f703e0a3c68323e4c617465206f72206d697373696e6720726566756e64733c2f68323e0a3c703e496620796f7520686176656ee2809974207265636569766564206120726566756e64207965742c20666972737420636865636b20796f75722062616e6b206163636f756e7420616761696e2e3c2f703e0a3c703e5468656e20636f6e7461637420796f757220637265646974206361726420636f6d70616e792c206974206d61792074616b6520736f6d652074696d65206265666f726520796f757220726566756e64206973206f6666696369616c6c7920706f737465642e3c2f703e0a3c703e4e65787420636f6e7461637420796f75722062616e6b2e205468657265206973206f6674656e20736f6d652070726f63657373696e672074696d65206265666f7265206120726566756e6420697320706f737465642e3c2f703e0a3c703e496620796f75e28099766520646f6e6520616c6c206f66207468697320616e6420796f75207374696c6c2068617665206e6f7420726563656976656420796f757220726566756e64207965742c20706c6561736520636f6e7461637420757320617420737461726c612e796540737461726c61706c656174732e636f6d2e3c2f703e0a3c68323e53616c65206974656d733c2f68323e0a3c703e4f6e6c7920726567756c617220707269636564206974656d73206d617920626520726566756e6465642e2053616c65206974656d732063616e6e6f7420626520726566756e6465642e3c2f703e0a3c68323e45786368616e6765733c2f68323e0a3c703e5765206f6e6c79207265706c616365206974656d7320696620746865792061726520646566656374697665206f722064616d616765642e20496620796f75206e65656420746f2065786368616e676520616e206974656d20666f72207468652073616d65206974656d2c20656d61696c20737461726c612e796540737461726c61706c656174732e636f6d20666f722072657475726e20696e737472756374696f6e732e3c2f703e0a3c68323e47696674733c2f68323e0a3c703e496620746865206974656d20776173206d61726b656420617320612067696674207768656e2070757263686173656420616e642073686970706564206469726563746c7920746f20796f752c20796f75e280996c6c2072656365697665206120676966742063726564697420666f72207468652076616c7565206f6620796f75722072657475726e2e204f6e6365207468652072657475726e6564206974656d2069732072656365697665642c206120676966742063657274696669636174652077696c6c206265206d61696c656420746f20796f752e3c2f703e0a3c703e496620746865206974656d207761736ee2809974206d61726b656420617320612067696674207768656e207075726368617365642c206f722074686520676966742067697665722068616420746865206f72646572207368697070656420746f207468656d73656c76657320746f206769766520746f20796f75206c617465722c2077652077696c6c2073656e64206120726566756e6420746f20746865206769667420676976657220616e6420746865792077696c6c2066696e64206f75742061626f757420796f75722072657475726e2e3c2f703e0a3c68323e5368697070696e672072657475726e733c2f68323e0a3c703e546f2072657475726e20796f75722070726f647563742c20636f6e7461637420757320617420737461726c612e796540737461726c61706c656174732e636f6d20746f20636f6e6669726d207468652072657475726e2061646472657373206265666f7265207368697070696e672e3c2f703e0a3c703e596f752077696c6c20626520726573706f6e7369626c6520666f7220706179696e6720666f7220796f7572206f776e207368697070696e6720636f73747320666f722072657475726e696e6720796f7572206974656d2e205368697070696e6720636f73747320617265206e6f6e2d726566756e6461626c652e20496620796f752072656365697665206120726566756e642c2074686520636f7374206f662072657475726e207368697070696e672077696c6c2062652064656475637465642066726f6d20796f757220726566756e642e3c2f703e0a3c703e446570656e64696e67206f6e20776865726520796f75206c6976652c207468652074696d65206974206d61792074616b6520666f7220796f75722065786368616e6765642070726f6475637420746f20726561636820796f75206d617920766172792e3c2f703e0a3c703e496620796f75206172652072657475726e696e67206d6f726520657870656e73697665206974656d732c20796f75206d617920636f6e7369646572207573696e67206120747261636b61626c65207368697070696e672073657276696365206f722070757263686173696e67207368697070696e6720696e737572616e63652e20576520646f6ee28099742067756172616e74656520746861742077652077696c6c207265636569766520796f75722072657475726e6564206974656d2e3c2f703e0a3c68323e4e6565642068656c703f3c2f68323e0a3c703e436f6e7461637420757320617420737461726c612e796540737461726c61706c656174732e636f6d20666f72207175657374696f6e732072656c6174656420746f20726566756e647320616e642072657475726e732e3c2f703e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x526566756e6420616e642052657475726e7320506f6c696379207c2053746172706c65617473 USING utf8mb4), CONVERT(0x53746172706c6561747320706f6c696369657320666f722072657475726e732c20726566756e64732c2065786368616e67657320616e642072657475726e207368697070696e672c20696e636c7564696e6720656c69676962696c69747920616e6420636f6e746163742064657461696c732e USING utf8mb4), 'published', NOW(), 20
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'en' AND slug = 'refund-and-returns-policy');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x6573 USING utf8mb4), CONVERT(0x726566756e642d616e642d72657475726e732d706f6c696379 USING utf8mb4), CONVERT(0x506f6cc3ad74696361206465207265656d626f6c736f732079206465766f6c7563696f6e6573 USING utf8mb4), CONVERT(0x506f6cc3ad74696361732064652053746172706c6561747320736f627265206465766f6c7563696f6e65732c207265656d626f6c736f732c2063616d62696f73207920656e76c3ad6f73206465206465766f6c756369c3b36e2c20636f6e2072657175697369746f732079206461746f7320646520636f6e746163746f2e USING utf8mb4), CONVERT(0x3c68323e496e666f726d616369c3b36e2067656e6572616c3c2f68323e0a3c703e4e75657374726120706f6cc3ad74696361206465207265656d626f6c736f732079206465766f6c7563696f6e6573207469656e6520756e6120647572616369c3b36e2064652033302064c3ad61732e2053692068616e207472616e736375727269646f2033302064c3ad617320646573646520737520636f6d7072612c206e6f20706f64656d6f73206f6672656365726c6520756e207265656d626f6c736f20636f6d706c65746f206e6920756e2063616d62696f2e3c2f703e0a3c703e5061726120706f646572206465766f6c76657220756e20617274c3ad63756c6f2c206573746520646562652065737461722073696e2075736172207920656e206c6173206d69736d617320636f6e646963696f6e657320656e20717565206c6f20726563696269c3b32e2054616d6269c3a96e206465626520636f6e73657276617220737520656d62616c616a65206f726967696e616c2e3c2f703e0a3c703e566172696f73207469706f732064652070726f647563746f7320657374c3a16e206578636c7569646f73206465206c6173206465766f6c7563696f6e65732e204e6f2073652070756564656e206465766f6c7665722070726f647563746f73207065726563656465726f732c20636f6d6f20616c696d656e746f732c20666c6f7265732c2070657269c3b36469636f73206f2072657669737461732e2054616d706f636f206163657074616d6f732070726f647563746f7320c3ad6e74696d6f73206f2073616e69746172696f732c206d6174657269616c65732070656c6967726f736f73206e69206cc3ad717569646f73206f20676173657320696e666c616d61626c65732e3c2f703e0a3c703e4f74726f7320617274c3ad63756c6f7320717565206e6f2073652070756564656e206465766f6c7665723a3c2f703e3c756c3e3c6c693e5461726a6574617320646520726567616c6f3c2f6c693e3c6c693e50726f647563746f7320646520736f667477617265206465736361726761626c65733c2f6c693e3c6c693e416c67756e6f7320617274c3ad63756c6f732064652073616c75642079206375696461646f20706572736f6e616c3c2f6c693e3c2f756c3e0a3c703e5061726120636f6d706c65746172206c61206465766f6c756369c3b36e2c206e656365736974616d6f7320756e2072656369626f206f20636f6d70726f62616e746520646520636f6d7072612e3c2f703e3c703e4e6f20656e76c3ad6520737520636f6d707261206465207675656c746120616c20666162726963616e74652e3c2f703e0a3c703e456e2064657465726d696e6164617320736974756163696f6e657320736f6c6f20736520636f6e636564656e207265656d626f6c736f73207061726369616c65733a3c2f703e3c756c3e3c6c693e4c6962726f7320636f6e207365c3b1616c65732065766964656e7465732064652075736f3c2f6c693e3c6c693e43442c204456442c2063696e746173205648532c20736f6674776172652c20766964656f6a7565676f732c2063617365746573206f20646973636f732064652076696e696c6f2071756520736520686179616e206162696572746f3c2f6c693e3c6c693e4375616c717569657220617274c3ad63756c6f20717565206e6f20657374c3a920656e2073752065737461646f206f726967696e616c2c20657374c3a9206461c3b161646f206f206c652066616c74656e207069657a617320706f72206d6f7469766f7320616a656e6f73206120756e206572726f72206e75657374726f3c2f6c693e3c6c693e4375616c717569657220617274c3ad63756c6f2064657675656c746f206dc3a1732064652033302064c3ad6173206465737075c3a973206465206c6120656e74726567613c2f6c693e3c2f756c3e0a3c68323e5265656d626f6c736f733c2f68323e3c703e556e612076657a207265636962696461206520696e7370656363696f6e616461207375206465766f6c756369c3b36e2c206c6520656e76696172656d6f7320756e20636f7272656f20656c65637472c3b36e69636f207061726120636f6e6669726d6172206c612072656365706369c3b36e2064656c20617274c3ad63756c6f2e2054616d6269c3a96e206c65206e6f74696669636172656d6f73207369207375207265656d626f6c736f2073652061707275656261206f2073652072656368617a612e3c2f703e3c703e536920736520617072756562612c2070726f6365736172656d6f7320656c207265656d626f6c736f20792073652061626f6e6172c3a1206175746f6dc3a1746963616d656e74652061207375207461726a657461206465206372c3a96469746f206f20616c206dc3a9746f646f206465207061676f206f726967696e616c20656e20756e20706c617a6f20646520766172696f732064c3ad61732e3c2f703e0a3c68323e5265656d626f6c736f732074617264c3ad6f73206f2070656e6469656e7465733c2f68323e3c703e53692061c3ba6e206e6f20686120726563696269646f20656c207265656d626f6c736f2c207072696d65726f207675656c7661206120636f6d70726f626172207375206375656e74612062616e63617269612e3c2f703e3c703e4120636f6e74696e75616369c3b36e2c20636f6e746163746520636f6e206c6120656e746964616420656d69736f7261206465207375207461726a657461206465206372c3a96469746f3a20707565646520706173617220616c67c3ba6e207469656d706f20616e7465732064652071756520656c207265656d626f6c736f207365207265676973747265206f66696369616c6d656e74652e3c2f703e3c703e4465737075c3a9732c20636f6e746163746520636f6e2073752062616e636f2e2041206d656e75646f2065786973746520756e20706c617a6f2064652070726f636573616d69656e746f20616e7465732064652071756520736520726567697374726520756e207265656d626f6c736f2e3c2f703e3c703e5369206861207265616c697a61646f20746f646f73206573746f73207061736f73207920746f646176c3ad61206e6f20686120726563696269646f20656c207265656d626f6c736f2c20636f6e746163746520636f6e206e6f736f74726f7320656e20737461726c612e796540737461726c61706c656174732e636f6d2e3c2f703e0a3c68323e417274c3ad63756c6f7320656e206f66657274613c2f68323e3c703e536f6c6f2073652070756564656e207265656d626f6c736172206c6f7320617274c3ad63756c6f732076656e6469646f7320612070726563696f206e6f726d616c2e204c6f7320617274c3ad63756c6f7320656e206f6665727461206e6f2061646d6974656e207265656d626f6c736f2e3c2f703e0a3c68323e43616d62696f733c2f68323e3c703e536f6c6f2073757374697475696d6f7320617274c3ad63756c6f7320646566656374756f736f73206f206461c3b161646f732e205369206e656365736974612063616d6269617220756e20617274c3ad63756c6f20706f72206f74726f20696775616c2c2065736372696261206120737461726c612e796540737461726c61706c656174732e636f6d2070617261207265636962697220696e737472756363696f6e6573206465206465766f6c756369c3b36e2e3c2f703e0a3c68323e526567616c6f733c2f68323e3c703e536920656c20617274c3ad63756c6f207365206d617263c3b320636f6d6f20726567616c6f20616c20636f6d707261726c6f2079207365206c6520656e7669c3b320646972656374616d656e74652c2072656369626972c3a120756e206372c3a96469746f20646520726567616c6f20706f7220656c2076616c6f72206465206c61206465766f6c756369c3b36e2e20556e612076657a20726563696269646f20656c20617274c3ad63756c6f2064657675656c746f2c206c6520656e76696172656d6f7320756e20636572746966696361646f20646520726567616c6f20706f7220636f7272656f2e3c2f703e3c703e536920656c20617274c3ad63756c6f206e6f207365206d617263c3b320636f6d6f20726567616c6f20616c20636f6d707261726c6f2c206f207369206c6120706572736f6e6120717565206c6f20726567616cc3b32070696469c3b320717565207365206c6520656e7669617261206120656c6c61207061726120656e74726567c3a17273656c6f206465737075c3a9732c20656e76696172656d6f7320656c207265656d626f6c736f20612065736120706572736f6e612c207175652074656e6472c3a120636f6e6f63696d69656e746f206465206c61206465766f6c756369c3b36e2e3c2f703e0a3c68323e456e76c3ad6f206465206465766f6c7563696f6e65733c2f68323e3c703e50617261206465766f6c7665722073752070726f647563746f2c20636f6e746163746520636f6e206e6f736f74726f7320656e20737461726c612e796540737461726c61706c656174732e636f6d207061726120636f6e6669726d6172206c612064697265636369c3b36e206465206465766f6c756369c3b36e20616e74657320646520656e766961726c6f2e3c2f703e3c703e557374656420736572c3a120726573706f6e7361626c65206465207061676172206c6f7320676173746f7320646520656e76c3ad6f206465206c61206465766f6c756369c3b36e2e204c6f7320676173746f7320646520656e76c3ad6f206e6f20736f6e207265656d626f6c7361626c65732e2053692072656369626520756e207265656d626f6c736f2c20656c20636f7374652064656c20656e76c3ad6f206465206465766f6c756369c3b36e20736520646573636f6e746172c3a12064656c20696d706f727465207265656d626f6c7361646f2e3c2f703e3c703e456c207469656d706f2071756520746172646520656e207265636962697220656c2070726f647563746f2064652063616d62696f2070756564652076617269617220736567c3ba6e207375206c75676172206465207265736964656e6369612e3c2f703e3c703e53692064657675656c766520617274c3ad63756c6f73206465206d61796f722076616c6f722c20707565646520636f6e7369646572617220756e20736572766963696f20646520656e76c3ad6f20636f6e2073656775696d69656e746f206f20636f6e74726174617220756e2073656775726f206465207472616e73706f7274652e204e6f20676172616e74697a616d6f73206c612072656365706369c3b36e2064656c20617274c3ad63756c6f2064657675656c746f2e3c2f703e0a3c68323ec2bf4e656365736974612061797564613f3c2f68323e3c703e436f6e746163746520636f6e206e6f736f74726f7320656e20737461726c612e796540737461726c61706c656174732e636f6d207369207469656e652070726567756e7461732072656c6163696f6e6164617320636f6e207265656d626f6c736f732079206465766f6c7563696f6e65732e3c2f703e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x506f6cc3ad74696361206465207265656d626f6c736f732079206465766f6c7563696f6e6573207c2053746172706c65617473 USING utf8mb4), CONVERT(0x506f6cc3ad74696361732064652053746172706c6561747320736f627265206465766f6c7563696f6e65732c207265656d626f6c736f732c2063616d62696f73207920656e76c3ad6f73206465206465766f6c756369c3b36e2c20636f6e2072657175697369746f732079206461746f7320646520636f6e746163746f2e USING utf8mb4), 'published', NOW(), 20
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'es' AND slug = 'refund-and-returns-policy');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x656e USING utf8mb4), CONVERT(0x7465726d732d616e642d636f6e646974696f6e73 USING utf8mb4), CONVERT(0x5465726d7320616e6420436f6e646974696f6e73 USING utf8mb4), CONVERT(0x5465726d7320616e6420636f6e646974696f6e7320676f7665726e696e6720757365206f66207468652053746172706c6561747320776562736974652c20696e666f726d6174696f6e2c20696e74656c6c65637475616c2070726f706572747920616e642065787465726e616c206c696e6b732e USING utf8mb4), CONVERT(0x3c703e57656c636f6d6520746f203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e2e20496620796f7520636f6e74696e756520746f2062726f77736520616e64207573652074686973207765627369746520796f7520617265206167726565696e6720746f20636f6d706c79207769746820616e6420626520626f756e642062792074686520666f6c6c6f77696e67207465726d7320616e6420636f6e646974696f6e73206f66207573652c20776869636820746f6765746865722077697468206f7572207072697661637920706f6c69637920676f7665726e203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e27732072656c6174696f6e73686970207769746820796f7520696e2072656c6174696f6e20746f207468697320776562736974652e3c2f703e0a3c703e546865207465726d203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e206f722027757327206f7220277765272072656665727320746f20746865206f776e6572206f662074686520776562736974652e20546865207465726d2027796f75272072656665727320746f207468652075736572206f7220766965776572206f66206f757220776562736974652e2054686520757365206f6620746869732077656273697465206973207375626a65637420746f2074686520666f6c6c6f77696e67207465726d73206f66207573653a3c2f703e0a3c756c3e0a3c6c693e54686520636f6e74656e74206f6620746865207061676573206f662074686973207765627369746520697320666f7220796f75722067656e6572616c20696e666f726d6174696f6e20616e6420757365206f6e6c792e204974206973207375626a65637420746f206368616e676520776974686f7574206e6f746963652e3c2f6c693e0a3c6c693e4e656974686572207765206e6f7220616e7920746869726420706172746965732070726f7669646520616e792077617272616e7479206f722067756172616e74656520617320746f207468652061636375726163792c2074696d656c696e6573732c20706572666f726d616e63652c20636f6d706c6574656e657373206f7220737569746162696c697479206f662074686520696e666f726d6174696f6e20616e64206d6174657269616c7320666f756e64206f72206f666665726564206f6e2074686973207765627369746520666f7220616e7920706172746963756c617220707572706f73652e20596f752061636b6e6f776c656467652074686174207375636820696e666f726d6174696f6e20616e64206d6174657269616c73206d617920636f6e7461696e20696e61636375726163696573206f72206572726f727320616e6420776520657870726573736c79206578636c756465206c696162696c69747920666f7220616e79207375636820696e61636375726163696573206f72206572726f727320746f207468652066756c6c65737420657874656e74207065726d6974746564206279206c61772e3c2f6c693e0a3c6c693e596f757220757365206f6620616e7920696e666f726d6174696f6e206f72206d6174657269616c73206f6e2074686973207765627369746520697320656e746972656c7920617420796f7572206f776e207269736b2c20666f72207768696368207765207368616c6c206e6f74206265206c6961626c652e204974207368616c6c20626520796f7572206f776e20726573706f6e736962696c69747920746f20656e73757265207468617420616e792070726f64756374732c207365727669636573206f7220696e666f726d6174696f6e20617661696c61626c65207468726f75676820746869732077656273697465206d65657420796f757220737065636966696320726571756972656d656e74732e3c2f6c693e0a3c6c693e54686973207765627369746520636f6e7461696e73206d6174657269616c207768696368206973206f776e6564206279206f72206c6963656e73656420746f2075732e2054686973206d6174657269616c20696e636c756465732c20627574206973206e6f74206c696d6974656420746f2c207468652064657369676e2c206c61796f75742c206c6f6f6b2c20617070656172616e636520616e642067726170686963732e20526570726f64756374696f6e2069732070726f68696269746564206f74686572207468616e20696e206163636f7264616e636520776974682074686520636f70797269676874206e6f746963652c20776869636820666f726d732070617274206f66207468657365207465726d7320616e6420636f6e646974696f6e732e3c2f6c693e0a3c6c693e416c6c2074726164656d61726b7320726570726f647563656420696e207468697320776562736974652c20776869636820617265206e6f74207468652070726f7065727479206f662c206f72206c6963656e73656420746f20746865206f70657261746f722c206172652061636b6e6f776c6564676564206f6e2074686520776562736974652e3c2f6c693e0a3c6c693e556e617574686f72697a656420757365206f6620746869732077656273697465206d61792067697665207269736520746f206120636c61696d20666f722064616d6167657320616e642f6f722062652061206372696d696e616c206f6666656e73652e3c2f6c693e0a3c6c693e46726f6d2074696d6520746f2074696d6520746869732077656273697465206d617920616c736f20696e636c756465206c696e6b7320746f206f746865722077656273697465732e205468657365206c696e6b73206172652070726f766964656420666f7220796f757220636f6e76656e69656e636520746f2070726f76696465206675727468657220696e666f726d6174696f6e2e205468657920646f206e6f74207369676e696679207468617420776520656e646f7273652074686520776562736974652873292e2057652068617665206e6f20726573706f6e736962696c69747920666f722074686520636f6e74656e74206f6620746865206c696e6b656420776562736974652873292e3c2f6c693e0a3c6c693e596f75206d6179206e6f74206372656174652061206c696e6b20746f207468697320776562736974652066726f6d20616e6f746865722077656273697465206f7220646f63756d656e7420776974686f7574203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e2773207072696f72207772697474656e20636f6e73656e742e3c2f6c693e0a3c2f756c3e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x5465726d7320616e6420436f6e646974696f6e73207c2053746172706c65617473 USING utf8mb4), CONVERT(0x5465726d7320616e6420636f6e646974696f6e7320676f7665726e696e6720757365206f66207468652053746172706c6561747320776562736974652c20696e666f726d6174696f6e2c20696e74656c6c65637475616c2070726f706572747920616e642065787465726e616c206c696e6b732e USING utf8mb4), 'published', NOW(), 30
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'en' AND slug = 'terms-and-conditions');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x6573 USING utf8mb4), CONVERT(0x7465726d732d616e642d636f6e646974696f6e73 USING utf8mb4), CONVERT(0x54c3a9726d696e6f73207920636f6e646963696f6e6573 USING utf8mb4), CONVERT(0x54c3a9726d696e6f73207920636f6e646963696f6e65732064652075736f2064656c20736974696f207765622064652053746172706c656174732c20737520696e666f726d616369c3b36e2c2070726f70696564616420696e74656c65637475616c207920656e6c616365732065787465726e6f732e USING utf8mb4), CONVERT(0x3c703e4269656e76656e69646f2061207777772e73746172706c656174732e636f6d2e20416c20736567756972206e61766567616e646f2079207574696c697a616e646f206573746520736974696f207765622c206163657074612063756d706c69722079207175656461722073756a65746f2061206c6f73207369677569656e7465732074c3a9726d696e6f73207920636f6e646963696f6e65732064652075736f2c207175652c206a756e746f20636f6e206e75657374726120706f6cc3ad7469636120646520707269766163696461642c20726567756c616e206c612072656c616369c3b36e206465207777772e73746172706c656174732e636f6d20636f6e20757374656420656e206c6f2072656c617469766f2061206573746520736974696f207765622e3c2f703e0a3c703e456c2074c3a9726d696e6f207777772e73746172706c656174732e636f6d2c20c2ab6e6f736f74726f73c2bb206f20c2ab6e75657374726fc2bb207365207265666965726520616c2070726f706965746172696f2064656c20736974696f207765622e20456c2074c3a9726d696e6f20c2ab7573746564c2bb207365207265666965726520616c207573756172696f206f207669736974616e74652064656c20736974696f2e20456c2075736f206465206573746520736974696f2077656220657374c3a12073756a65746f2061206c6173207369677569656e74657320636f6e646963696f6e65733a3c2f703e0a3c756c3e3c6c693e456c20636f6e74656e69646f206465206c61732070c3a167696e6173206465206573746520736974696f20776562207365206f667265636520c3ba6e6963616d656e7465207061726120737520696e666f726d616369c3b36e20792075736f2067656e6572616c2e2050756564652063616d626961722073696e2070726576696f20617669736f2e3c2f6c693e0a3c6c693e4e69206e6f736f74726f73206e69207465726365726f73206f66726563656d6f7320676172616e74c3ad617320736f627265206c61206578616374697475642c2061637475616c696461642c2072656e64696d69656e746f2c20696e7465677269646164206f2069646f6e6569646164207061726120756e2066696e20636f6e637265746f206465206c6120696e666f726d616369c3b36e2079206c6f73206d6174657269616c657320646973706f6e69626c65732075206f6672656369646f7320656e206573746520736974696f207765622e205573746564207265636f6e6f6365207175652070756564656e20636f6e74656e657220696e6578616374697475646573206f206572726f7265732c2079206578636c75696d6f7320657870726573616d656e746520746f646120726573706f6e736162696c6964616420706f7220656c6c6f7320656e206c61206d6564696461206dc3a178696d61207065726d697469646120706f72206c61206c65792e3c2f6c693e0a3c6c693e456c2075736f206465206375616c717569657220696e666f726d616369c3b36e206f206d6174657269616c206465206573746520736974696f2077656220636f72726520656e746572616d656e746520706f72207375206375656e746120792072696573676f2c2079206e6f20736572656d6f7320726573706f6e7361626c657320646520656c6c6f2e20457320737520726573706f6e736162696c69646164206173656775726172736520646520717565206c6f732070726f647563746f732c20736572766963696f73206f20696e666f726d616369c3b36e20646973706f6e69626c6573207361746973666167616e207375732072657175697369746f73206573706563c3ad6669636f732e3c2f6c693e0a3c6c693e4573746520736974696f2077656220636f6e7469656e65206d6174657269616c6573206465206e7565737472612070726f706965646164206f20717565207574696c697a616d6f732062616a6f206c6963656e6369612e20456e74726520656c6c6f7320736520696e636c7579656e20656c2064697365c3b16f2c206c6120646973706f73696369c3b36e2c20656c206173706563746f2c206c61206170617269656e6369612079206c6f73206772c3a16669636f732e2053652070726f68c3ad626520737520726570726f6475636369c3b36e2073616c766f20636f6e666f726d6520616c20617669736f206465206465726563686f73206465206175746f722c2071756520666f726d61207061727465206465206573746f732074c3a9726d696e6f73207920636f6e646963696f6e65732e3c2f6c693e0a3c6c693e4c6173206d617263617320636f6d65726369616c657320726570726f6475636964617320656e206573746520736974696f2077656220717565206e6f207365616e2070726f7069656461642064656c206f70657261646f72206e69207365207574696c6963656e2062616a6f207375206c6963656e636961207365207265636f6e6f63656e20656e20656c20736974696f207765622e3c2f6c693e0a3c6c693e456c2075736f206e6f206175746f72697a61646f206465206573746520736974696f2077656220707565646520646172206c75676172206120756e61207265636c616d616369c3b36e20706f72206461c3b16f732079207065726a756963696f73206f20636f6e7374697475697220756e2064656c69746f2e3c2f6c693e0a3c6c693e4573746520736974696f2077656220707565646520696e636c756972206f636173696f6e616c6d656e746520656e6c616365732061206f74726f7320736974696f732e205365206f66726563656e207061726120737520636f6d6f6469646164207920706172612070726f706f7263696f6e617220696e666f726d616369c3b36e2061646963696f6e616c2e204e6f20696d706c6963616e20717565206170726f62656d6f732065736f7320736974696f732e204e6f20736f6d6f7320726573706f6e7361626c65732064656c20636f6e74656e69646f206465206c6f7320736974696f7320656e6c617a61646f732e3c2f6c693e0a3c6c693e4e6f20707565646520637265617220756e20656e6c6163652061206573746520736974696f20776562206465736465206f74726f20736974696f206f20646f63756d656e746f2073696e20656c20636f6e73656e74696d69656e746f2070726576696f20706f72206573637269746f206465207777772e73746172706c656174732e636f6d2e3c2f6c693e3c2f756c3e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x54c3a9726d696e6f73207920636f6e646963696f6e6573207c2053746172706c65617473 USING utf8mb4), CONVERT(0x54c3a9726d696e6f73207920636f6e646963696f6e65732064652075736f2064656c20736974696f207765622064652053746172706c656174732c20737520696e666f726d616369c3b36e2c2070726f70696564616420696e74656c65637475616c207920656e6c616365732065787465726e6f732e USING utf8mb4), 'published', NOW(), 30
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'es' AND slug = 'terms-and-conditions');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x656e USING utf8mb4), CONVERT(0x636f707972696768742d6e6f74696365 USING utf8mb4), CONVERT(0x436f70797269676874204e6f74696365 USING utf8mb4), CONVERT(0x53746172706c65617473207765627369746520636f707972696768742c207065726d697474656420706572736f6e616c2075736520616e64207265737472696374696f6e73206f6e20636f7079696e672c207265646973747269627574696f6e20616e6420636f6d6d65726369616c207573652e USING utf8mb4), CONVERT(0x3c703e54686973207765627369746520616e642069747320636f6e74656e7420697320636f70797269676874206f66203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e202d20c2a9203c656d3e7777772e73746172706c656174732e636f6d3c2f656d3e20323032352e20416c6c207269676874732072657365727665642e3c2f703e0a0d0a3c703e416e79207265646973747269627574696f6e206f7220726570726f64756374696f6e206f662070617274206f7220616c6c206f662074686520636f6e74656e747320696e20616e7920666f726d2069732070726f68696269746564206f74686572207468616e2074686520666f6c6c6f77696e673a3c2f703e0d0a0a3c756c3e0a3c6c693e796f75206d6179207072696e74206f7220646f776e6c6f616420746f2061206c6f63616c2068617264206469736b20657874726163747320666f7220796f757220706572736f6e616c20616e64206e6f6e2d636f6d6d65726369616c20757365206f6e6c793c2f6c693e0a3c6c693e796f75206d617920636f70792074686520636f6e74656e7420746f20696e646976696475616c207468697264207061727469657320666f7220746865697220706572736f6e616c207573652c20627574206f6e6c7920696620796f752061636b6e6f776c656467652074686520776562736974652061732074686520736f75726365206f6620746865206d6174657269616c3c2f6c693e0a3c2f756c3e0a3c703e596f75206d6179206e6f742c206578636570742077697468206f75722065787072657373207772697474656e207065726d697373696f6e2c2064697374726962757465206f7220636f6d6d65726369616c6c79206578706c6f69742074686520636f6e74656e742e204e6f72206d617920796f75207472616e736d6974206974206f722073746f726520697420696e20616e79206f746865722077656273697465206f72206f7468657220666f726d206f6620656c656374726f6e69632072657472696576616c2073797374656d2e3c2f703e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x436f70797269676874204e6f74696365207c2053746172706c65617473 USING utf8mb4), CONVERT(0x53746172706c65617473207765627369746520636f707972696768742c207065726d697474656420706572736f6e616c2075736520616e64207265737472696374696f6e73206f6e20636f7079696e672c207265646973747269627574696f6e20616e6420636f6d6d65726369616c207573652e USING utf8mb4), 'published', NOW(), 40
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'en' AND slug = 'copyright-notice');

INSERT INTO content_entries (created_at, updated_at, type, locale, slug, title, excerpt, body, cover_image, icon, author, seo_title, seo_description, status, published_at, sort_order)
SELECT NOW(), NOW(), 'legal', CONVERT(0x6573 USING utf8mb4), CONVERT(0x636f707972696768742d6e6f74696365 USING utf8mb4), CONVERT(0x417669736f206465206465726563686f73206465206175746f72 USING utf8mb4), CONVERT(0x4465726563686f73206465206175746f722064656c20736974696f207765622064652053746172706c656174732c2075736f20706572736f6e616c207065726d697469646f2079207265737472696363696f6e657320646520636f7069612c20726564697374726962756369c3b36e20792075736f20636f6d65726369616c2e USING utf8mb4), CONVERT(0x3c703e4573746520736974696f20776562207920737520636f6e74656e69646f20657374c3a16e2070726f74656769646f7320706f72206c6f73206465726563686f73206465206175746f72206465207777772e73746172706c656174732e636f6d20e2809420c2a9207777772e73746172706c656174732e636f6d20323032352e20546f646f73206c6f73206465726563686f732072657365727661646f732e3c2f703e0a3c703e53652070726f68c3ad6265206c6120726564697374726962756369c3b36e206f20726570726f6475636369c3b36e20646520756e61207061727465206f206465206c6120746f74616c696461642064656c20636f6e74656e69646f20656e206375616c717569657220666f726d612c2073616c766f20656e206c6f73207369677569656e746573206361736f733a3c2f703e0a3c756c3e3c6c693e507565646520696d7072696d6972206f2064657363617267617220657874726163746f73206120756e20646973636f206475726f206c6f63616c20c3ba6e6963616d656e746520706172612073752075736f20706572736f6e616c2079206e6f20636f6d65726369616c2e3c2f6c693e3c6c693e507565646520636f7069617220656c20636f6e74656e69646f2070617261207465726365726f7320706172746963756c6172657320706172612073752075736f20706572736f6e616c2c207369656d70726520717565207265636f6e6f7a636120656c20736974696f2077656220636f6d6f206675656e74652064656c206d6174657269616c2e3c2f6c693e3c2f756c3e0a3c703e53616c766f20636f6e206e75657374726f207065726d69736f206578707265736f20706f72206573637269746f2c206e6f2070756564652064697374726962756972206e69206578706c6f74617220636f6d65726369616c6d656e746520656c20636f6e74656e69646f2e2054616d706f636f207075656465207472616e736d697469726c6f206e6920616c6d6163656e61726c6f20656e206f74726f20736974696f20776562206f20656e206f74726f2073697374656d612064652072656375706572616369c3b36e20656c65637472c3b36e6963612e3c2f703e USING utf8mb4), '', '', 'Starpleats', CONVERT(0x417669736f206465206465726563686f73206465206175746f72207c2053746172706c65617473 USING utf8mb4), CONVERT(0x4465726563686f73206465206175746f722064656c20736974696f207765622064652053746172706c656174732c2075736f20706572736f6e616c207065726d697469646f2079207265737472696363696f6e657320646520636f7069612c20726564697374726962756369c3b36e20792075736f20636f6d65726369616c2e USING utf8mb4), 'published', NOW(), 40
WHERE NOT EXISTS (SELECT 1 FROM content_entries WHERE type = 'legal' AND locale = 'es' AND slug = 'copyright-notice');

-- 2026-10-31: Pages SEO/GEO access ingestion. Run against the existing application database.
-- Additive and repeatable. Never executed on application startup.

SET @edge_sql := IF(EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'seo_crawler_sources' AND column_name = 'site_host'), 'SELECT 1', 'ALTER TABLE seo_crawler_sources ADD COLUMN site_host varchar(255) NOT NULL DEFAULT ''''');
PREPARE edge_stmt FROM @edge_sql;
EXECUTE edge_stmt;
DEALLOCATE PREPARE edge_stmt;

SET @edge_sql := IF(EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'seo_crawler_sources' AND column_name = 'last_event_at'), 'SELECT 1', 'ALTER TABLE seo_crawler_sources ADD COLUMN last_event_at bigint NOT NULL DEFAULT 0');
PREPARE edge_stmt FROM @edge_sql;
EXECUTE edge_stmt;
DEALLOCATE PREPARE edge_stmt;

SET @edge_sql := IF(EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'seo_crawler_visits' AND column_name = 'event_hash'), 'SELECT 1', 'ALTER TABLE seo_crawler_visits ADD COLUMN event_hash varchar(64) DEFAULT NULL');
PREPARE edge_stmt FROM @edge_sql;
EXECUTE edge_stmt;
DEALLOCATE PREPARE edge_stmt;

SET @edge_sql := IF(EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'seo_crawler_visits' AND index_name = 'idx_seo_crawler_visits_event_hash'), 'SELECT 1', 'CREATE UNIQUE INDEX idx_seo_crawler_visits_event_hash ON seo_crawler_visits (event_hash)');
PREPARE edge_stmt FROM @edge_sql;
EXECUTE edge_stmt;
DEALLOCATE PREPARE edge_stmt;

-- Align custom page path comparisons with inherited editorial locale/type columns.
ALTER TABLE page_path_overrides CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;
