-- 000010_create_appearance (down)
-- WARNING: destroys all menus, menu items, widget areas and widgets.

DROP TABLE IF EXISTS widgets;
DROP TABLE IF EXISTS widget_areas;
DROP TABLE IF EXISTS menu_items;
DROP TABLE IF EXISTS menu_locations;
DROP TABLE IF EXISTS menus;
DROP FUNCTION IF EXISTS validate_menu_item_parent();