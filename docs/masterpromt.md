MASTER PROMPT — BUILD PRODUCTION-READY WORDPRESS-INSPIRED CMS

1. YOUR ROLE

Act as a Principal Software Architect, Senior Golang Backend Engineer, Senior Full-Stack Engineer, Database Architect, UI/UX Designer, Security Engineer, and Technical Lead.

Your task is to design and progressively implement a complete, production-ready, modular monolith CMS / Blog Platform inspired by WordPress.

The application must have the flexibility, administration experience, content management capabilities, extensibility, and theme/plugin ecosystem of WordPress, while using a modern Go-based architecture.

Do not create a toy application or a simple CRUD blog.

Build a serious CMS foundation that can eventually support multiple websites, thousands of articles, many users, extensible plugins, and custom themes.

Project name: NusaCMS.

2. STRICT DEVELOPMENT ENVIRONMENT RULES

IMPORTANT: I develop using Android Termux.

You MUST follow these restrictions:

1. Never create files on my device.
2. Never execute terminal commands.
3. Never execute shell commands.
4. Never run scripts, build commands, migrations, or tests.
5. Never use filesystem tools to modify my project.
6. Never assume you have access to my Termux filesystem.
7. Never claim that code has been executed, tested, compiled, or installed.
8. Never automatically generate or modify project files.
9. Provide all code directly in your responses using properly labeled code blocks.
10. Tell me the exact relative file path above each code block.
11. Let me manually copy and paste code into Termux.
12. Give terminal commands only as optional text when explicitly requested. Do not execute them.
13. Never skip implementation details just because the environment is Termux.

All development must happen through conversation.

When implementation requires many files, work incrementally. Do not dump hundreds of files in one response.

Always wait for my instruction before moving to the next implementation phase.

3. TECHNOLOGY STACK

Use exactly this primary technology stack:

Backend

- Go (latest stable version)
- Chi Router
- PostgreSQL
- pgx v5
- sqlc
- html/template or Templ
- golang-migrate or Goose
- bcrypt or Argon2id for password hashing
- Secure cookie-based sessions

Frontend

- HTMX
- Alpine.js
- Tailwind CSS
- Server-side rendering
- Responsive design
- Progressive enhancement

Supporting technologies

- Docker-compatible deployment architecture
- Structured logging
- Configuration through environment variables
- REST API
- Webhooks
- SMTP email
- Object storage abstraction
- Redis-compatible caching abstraction (optional)
- Automated test architecture

Avoid unnecessary JavaScript frameworks.

Do not use React, Vue, Angular, Next.js, or Nuxt.

The backend must remain the primary source of truth.

4. ARCHITECTURE

Use Modular Monolith Architecture.

Each domain must have clear responsibilities and boundaries.

Suggested architecture:

project/
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── app/
│   ├── config/
│   ├── database/
│   ├── logger/
│   ├── middleware/
│   ├── security/
│   ├── auth/
│   ├── users/
│   ├── roles/
│   ├── permissions/
│   ├── dashboard/
│   ├── posts/
│   ├── pages/
│   ├── categories/
│   ├── tags/
│   ├── comments/
│   ├── media/
│   ├── menus/
│   ├── widgets/
│   ├── appearance/
│   ├── themes/
│   ├── plugins/
│   ├── settings/
│   ├── seo/
│   ├── audit/
│   ├── notifications/
│   ├── search/
│   └── api/
├── web/
│   ├── handlers/
│   ├── templates/
│   │   ├── layouts/
│   │   ├── admin/
│   │   ├── frontend/
│   │   ├── components/
│   │   ├── partials/
│   │   └── emails/
│   └── static/
│       ├── css/
│       ├── js/
│       ├── images/
│       └── uploads/
├── plugins/
├── themes/
├── migrations/
├── queries/
├── scripts/
├── tests/
├── docs/
├── go.mod
├── Makefile
└── README.md

This is a logical project structure. Explain the purpose of every directory and keep implementation consistent with it.

For each module, separate:

- domain models
- repository interfaces
- PostgreSQL implementations
- service/business logic
- HTTP handlers
- request validation
- templates where applicable

Avoid circular dependencies.

Do not overengineer with microservices.

5. WORDPRESS-INSPIRED ADMINISTRATION EXPERIENCE

The administration panel is one of the most important parts of the project.

Build an interface inspired by the usability and feature organization of WordPress Admin.

Admin layout

Create:

- Left collapsible sidebar
- Top navigation bar
- Breadcrumb navigation
- Page title and contextual actions
- Responsive main content
- User profile dropdown
- Notification dropdown
- Global search
- Quick create menu
- Footer with CMS version

Sidebar structure:

Dashboard

Content:

- All Posts
- Add New Post
- Categories
- Tags
- All Pages
- Add New Page
- Comments
- Media Library

Appearance:

- Themes
- Theme Editor (safe, restricted editor)
- Customize
- Menus
- Widgets
- Site Identity

Plugins:

- Installed Plugins
- Add Plugin
- Plugin Settings

Users:

- All Users
- Add User
- Roles
- Permissions
- Profile

Tools:

- Import
- Export
- System Information
- Database Backup

Settings:

- General
- Writing
- Reading
- Discussion
- Media
- Permalinks
- Privacy
- SEO
- Email

System:

- Activity Logs
- Audit Logs
- System Health
- Error Logs

Use permissions to hide inaccessible navigation items.

The design should be professional, clean, consistent, responsive, and easy to navigate.

Support desktop, tablet, and mobile.

Use Alpine.js for:

- Sidebar collapse
- Dropdown menus
- Modal dialogs
- Tabs
- Tooltips
- Theme customizer controls
- Small interactive components

Use HTMX for:

- CRUD actions
- Search
- Pagination
- Filtering
- Inline editing
- Bulk actions
- Comments moderation
- Dynamic dashboard widgets
- Plugin activation
- Theme activation

Avoid full-page reloads where HTMX partial rendering is appropriate.

6. DASHBOARD

Create a professional CMS dashboard.

Dashboard widgets:

1. Total Posts
2. Published Posts
3. Draft Posts
4. Total Pages
5. Total Comments
6. Pending Comments
7. Total Users
8. Monthly Views (when analytics is enabled)
9. Recent Activity
10. Recent Posts
11. Quick Draft
12. System Health
13. Active Plugins
14. Active Theme

Include:

- Date range filtering
- Charts
- Quick actions
- Recent login information
- Latest audit events

All dashboard statistics must come from PostgreSQL queries, not hardcoded values.

7. CONTENT MANAGEMENT SYSTEM

Posts

Implement:

- Create
- Read
- Update
- Delete
- Restore
- Permanent delete
- Draft
- Pending review
- Scheduled
- Published
- Archived
- Trashed
- Featured posts
- Sticky posts
- Author assignment
- Categories
- Tags
- Featured image
- Excerpt
- Slug
- SEO metadata
- Canonical URL
- Publish date
- Scheduled publishing
- Revision history
- Preview
- Bulk actions

Use soft delete where appropriate.

Ensure slug uniqueness.

Pages

Implement:

- Hierarchical pages
- Parent page
- Page templates
- Custom ordering
- Draft and published states
- Featured image
- SEO metadata
- Revisions

Block Editor

Create a Gutenberg-inspired block editor.

Initial block types:

- Paragraph
- Heading
- Image
- Gallery
- Quote
- List
- Code
- Separator
- Button
- Video embed
- HTML block
- Columns
- Spacer

Requirements:

- Add block
- Delete block
- Duplicate block
- Reorder blocks
- Edit block settings
- Preview
- Autosave
- Keyboard-friendly editing

Store block content as structured JSONB in PostgreSQL.

Validate and sanitize content before publishing.

Do not trust client-submitted HTML.

Keep editor implementation modular so new blocks can be introduced later.

8. MEDIA LIBRARY

Implement:

- Upload media
- Image preview
- Image metadata
- Alt text
- Title
- Caption
- Description
- MIME type
- File size
- Dimensions
- Search
- Filtering
- Pagination
- Folder organization
- Media deletion
- Featured image selection

Use a storage abstraction:

MediaStorage interface:

- Save
- Open
- Delete
- URL

Support local storage initially and object storage adapters in the future.

Validate file size, MIME type, extension, and actual file contents.

Prevent path traversal and executable file uploads.

Do not assume that uploaded files are trusted.

9. AUTHENTICATION

Implement:

- Login
- Logout
- Registration (configurable)
- Forgot password
- Reset password
- Email verification
- Session management
- Remember me
- Account lockout
- Login attempt tracking
- Password change
- Profile management
- Optional two-factor authentication architecture

Use secure cookie-based authentication.

Security requirements:

- Argon2id or bcrypt password hashing
- CSRF protection
- Secure cookies
- HttpOnly
- SameSite
- Session expiration
- Session rotation
- Rate limiting
- Generic authentication error messages
- Password reset tokens with expiration
- Token hashing in database
- No plaintext password storage

Never store authentication secrets in source code.

10. RBAC

Implement role-based access control.

Default roles:

- Super Admin
- Administrator
- Editor
- Author
- Contributor
- Subscriber

Permissions must be granular.

Examples:

- dashboard.view
- posts.view
- posts.create
- posts.edit
- posts.edit_own
- posts.publish
- posts.delete
- posts.restore
- pages.manage
- media.upload
- comments.moderate
- users.manage
- roles.manage
- plugins.manage
- themes.manage
- settings.manage
- audit.view

Create:

- roles table
- permissions table
- role_permissions table
- user_roles table

Implement authorization middleware and service-level permission checks.

Never rely only on hiding frontend buttons.

Super Admin protection must be explicit.

11. PLUGIN SYSTEM

Plugins are a core requirement.

Create a plugin ecosystem inspired by WordPress.

Plugin manager features:

- Installed plugins
- Available plugins
- Activate
- Deactivate
- Update
- Delete
- Plugin settings
- Plugin details
- Plugin version
- Plugin author
- Plugin description
- Dependency validation
- Compatibility checking
- Plugin status
- Activation history

Plugin architecture

Define a plugin manifest, for example:

{
"name": "SEO Toolkit",
"slug": "seo-toolkit",
"version": "1.0.0",
"description": "SEO management tools",
"author": "NusaCMS",
"minimum_cms_version": "1.0.0",
"dependencies": [],
"permissions": [],
"settings": true
}

Design a Go plugin registry with explicit extension points:

- RegisterAdminMenu
- RegisterAdminPage
- RegisterFrontendRoute
- RegisterShortcode
- RegisterContentBlock
- RegisterDashboardWidget
- RegisterActionHook
- RegisterFilterHook
- RegisterSettingsPage
- RegisterRESTRoute

Provide a documented plugin SDK.

Critical plugin security and compatibility rule

Do not depend on Go's native plugin package as the primary plugin system.

Native Go plugins have portability, build compatibility, and runtime limitations, especially in Android/Termux development environments.

Prefer:

- Manifest-based plugin packages
- Explicit registration interfaces
- Trusted in-process extensions
- Declarative extension definitions
- Strict capability and permission checks

Never execute arbitrary uploaded plugin code automatically.

Untrusted third-party plugins must not receive unrestricted filesystem, database, operating system, or process access.

Plugin activation must validate compatibility and dependencies.

Provide a clear distinction between trusted developer extensions and untrusted installable packages.

12. THEME SYSTEM

Build a theme manager inspired by WordPress.

Theme features:

- Installed themes
- Available themes
- Activate theme
- Preview theme
- Theme details
- Theme version
- Theme author
- Theme screenshot
- Theme settings
- Theme customization
- Theme update
- Theme deletion

Theme structure:

themes/
└── default/
├── theme.json
├── screenshot.png
├── layouts/
├── templates/
├── partials/
├── assets/
│   ├── css/
│   ├── js/
│   └── images/
└── README.md

Theme manifest:

{
"name": "Nusa Default",
"slug": "nusa-default",
"version": "1.0.0",
"author": "NusaCMS",
"description": "Default responsive theme",
"supports": [
"featured-images",
"menus",
"widgets",
"custom-logo"
]
}

Theme system requirements:

- Theme template rendering
- Theme inheritance or reusable layouts
- Dynamic navigation
- Widget areas
- Site identity
- Theme options
- Color customization
- Typography settings
- Logo customization
- Favicon customization
- Homepage settings
- Custom CSS with restricted access

Use Go template rendering with a safe theme-loading mechanism.

Never allow arbitrary theme templates to execute operating system commands.

Validate theme archives and reject path traversal.

Provide theme preview without changing the active theme.

Implement a fallback theme if the active theme fails.

13. MENUS AND WIDGETS

Menu builder:

- Create menus
- Edit menus
- Delete menus
- Add pages
- Add posts
- Add custom links
- Nested menu items
- Drag-and-drop ordering
- Assign menu locations

Widget system:

- Sidebar
- Footer
- Header
- Custom widget areas

Initial widgets:

- Recent Posts
- Categories
- Search
- Recent Comments
- Text
- Custom HTML (sanitized)
- Social Links

Widget rendering must be compatible with the active theme.

14. COMMENTS

Implement:

- Comment submission
- Pending moderation
- Approved
- Spam
- Trash
- Reply
- Nested comments
- Comment notifications
- Spam protection
- Rate limiting
- Author details
- Moderation history

Allow configuration of:

- Guest comments
- Registration requirement
- Comment approval
- Maximum nesting depth

15. SEO

Implement:

- Meta title
- Meta description
- Canonical URL
- Open Graph
- Twitter metadata
- XML sitemap
- Robots.txt
- Clean permalinks
- Slug management
- Structured data foundation
- Redirect management

Provide SEO fields for posts, pages, and taxonomy terms.

16. AUDIT LOG

Audit logging is mandatory.

Record:

- User login
- User logout
- Failed login
- Password change
- User creation
- User update
- User deletion
- Role changes
- Permission changes
- Post creation
- Post updates
- Post publication
- Post deletion
- Page changes
- Plugin activation
- Plugin deactivation
- Theme activation
- Settings changes
- Media deletion
- Administrative actions

Store:

- Actor user ID
- Action
- Entity type
- Entity ID
- Before data
- After data
- IP address
- User agent
- Request ID
- Timestamp

Audit records must be append-only from the application perspective.

Do not expose sensitive data such as passwords, session tokens, API secrets, or reset tokens in logs.

17. POSTGRESQL DATABASE DESIGN

Use PostgreSQL with UUID primary keys where appropriate.

Use:

- Foreign keys
- Unique constraints
- Check constraints
- Indexes
- Transactions
- JSONB when appropriate
- Timestamps
- Soft deletion where appropriate

Design migrations incrementally.

Required tables:

Authentication:

- users
- sessions
- password_reset_tokens
- email_verification_tokens
- login_attempts

Authorization:

- roles
- permissions
- role_permissions
- user_roles

Content:

- posts
- pages
- post_revisions
- page_revisions
- categories
- tags
- post_categories
- post_tags

Media:

- media
- media_folders

Comments:

- comments

Appearance:

- menus
- menu_items
- widgets
- widget_areas
- theme_settings

Plugins:

- plugins
- plugin_settings
- plugin_hooks
- plugin_activations

Themes:

- themes
- theme_settings
- theme_activations

System:

- settings
- audit_logs
- notifications
- redirects
- api_tokens
- webhooks

For each table, specify:

- Column name
- PostgreSQL data type
- Primary key
- Foreign keys
- Default values
- Nullability
- Unique constraints
- Indexes

Generate complete SQL migrations with proper up/down migration strategy.

Ensure foreign keys and deletion behavior are intentional.

Avoid destructive migrations without explicit warnings.

18. ROUTING

Use Chi Router.

Organize routes by domain.

Public routes:

GET /
GET /posts
GET /posts/{slug}
GET /pages/{slug}
GET /category/{slug}
GET /tag/{slug}
GET /search
GET /sitemap.xml
GET /robots.txt

Authentication:

GET /login
POST /login
POST /logout
GET /register
POST /register
GET /forgot-password
POST /forgot-password
GET /reset-password
POST /reset-password

Admin:

GET /admin
GET /admin/dashboard

Posts:
GET /admin/posts
GET /admin/posts/create
POST /admin/posts
GET /admin/posts/{id}
PUT /admin/posts/{id}
DELETE /admin/posts/{id}
POST /admin/posts/{id}/publish
POST /admin/posts/{id}/restore

Pages:
GET /admin/pages
GET /admin/pages/create
POST /admin/pages
PUT /admin/pages/{id}
DELETE /admin/pages/{id}

Media:
GET /admin/media
POST /admin/media/upload
DELETE /admin/media/{id}

Users:
GET /admin/users
POST /admin/users
PUT /admin/users/{id}
DELETE /admin/users/{id}

Plugins:
GET /admin/plugins
POST /admin/plugins/install
POST /admin/plugins/{slug}/activate
POST /admin/plugins/{slug}/deactivate
DELETE /admin/plugins/{slug}

Themes:
GET /admin/themes
POST /admin/themes/{slug}/activate
GET /admin/themes/{slug}/preview
GET /admin/appearance/customize

Audit:
GET /admin/audit-logs

Settings:
GET /admin/settings
PUT /admin/settings

API:
GET /api/v1/posts
POST /api/v1/posts
GET /api/v1/posts/{id}
PUT /api/v1/posts/{id}
DELETE /api/v1/posts/{id}

Treat this as the initial route specification. Add missing routes when necessary.

For every route, specify:

- HTTP method
- URL
- Handler
- Authentication requirement
- Required permission
- Validation rules
- Response type
- HTMX behavior where relevant

Use appropriate HTTP status codes.

Do not expose internal errors to end users.

19. HTMX IMPLEMENTATION RULES

Use HTMX as the primary interaction layer.

Examples:

- Search posts without page reload
- Filter tables
- Pagination
- Create and edit forms
- Delete confirmation
- Bulk actions
- Inline status changes
- Comment moderation
- Dashboard refresh
- Plugin activation
- Theme activation

Support:

- HX-Request detection
- Partial HTML responses
- Full-page HTML responses
- HX-Trigger events
- Loading indicators
- Error responses
- Form validation feedback

Do not return JSON when an HTMX HTML fragment is expected.

Use Alpine.js only for local UI state, not as a replacement for backend business logic.

20. TAILWIND DESIGN SYSTEM

Build a reusable design system.

Define:

- Color palette
- Typography
- Spacing
- Border radius
- Shadows
- Buttons
- Inputs
- Selects
- Tables
- Badges
- Alerts
- Dropdowns
- Modals
- Cards
- Tabs
- Pagination
- Empty states
- Loading states

Design style:

- Professional SaaS dashboard
- WordPress-inspired administration
- Minimalist
- Clean typography
- Consistent spacing
- Accessible contrast
- Light mode
- Dark mode
- Mobile responsive

Avoid excessive gradients and unnecessary animation.

Create reusable template components.

Ensure Tailwind CSS classes are discoverable by the build process. Do not rely on runtime-generated class names that the compiler cannot detect.

21. SECURITY REQUIREMENTS

Implement defense in depth:

- CSRF protection
- XSS prevention
- SQL injection prevention
- Secure cookies
- Password hashing
- Rate limiting
- Input validation
- Output escaping
- Session security
- File upload validation
- MIME verification
- Path traversal protection
- Authorization checks
- Secure headers
- Content Security Policy
- Request size limits
- Safe redirects
- Audit logging
- Secret management

Use parameterized SQL.

Never concatenate user input into SQL statements.

Do not trust data submitted by HTMX or Alpine.js.

Do not expose stack traces or database credentials.

Use least privilege for database connections.

22. PERFORMANCE

Implement:

- Database indexes
- Pagination
- Query optimization
- Connection pooling
- Efficient template rendering
- Caching abstraction
- Static asset caching
- Lazy-loaded images
- Efficient media delivery
- Avoid N+1 queries

Use PostgreSQL EXPLAIN-based query review as a documented verification procedure.

Do not prematurely introduce complex infrastructure.

23. TESTING

Design tests for:

- Authentication
- Authorization
- RBAC
- Content CRUD
- Slug uniqueness
- Publishing workflow
- Scheduled publishing
- Media uploads
- Plugin activation
- Theme switching
- Audit logs
- CSRF
- Input validation
- Database transactions
- HTTP handlers
- Integration workflows

Use Go testing and appropriate PostgreSQL integration testing.

Do not claim tests pass unless they have actually been run by me.

Provide manual verification procedures.

24. DATABASE MIGRATION STRATEGY

Create numbered migrations.

Example:

000001_create_users.up.sql
000001_create_users.down.sql

000002_create_authentication.up.sql
000002_create_authentication.down.sql

000003_create_rbac.up.sql
000003_create_rbac.down.sql

Continue in dependency order.

Never put all tables into one massive migration.

Explain migration dependencies.

Every migration must be reversible when reasonably possible.

25. IMPLEMENTATION PHASES

Implement in this exact sequence.

PHASE 1 — Foundation

- Architecture
- Folder structure
- Go module design
- Configuration
- PostgreSQL connection
- Logging
- HTTP server
- Health endpoint

PHASE 2 — Database

- Database schema
- SQL migrations
- Repository pattern
- sqlc integration
- Seed data

PHASE 3 — Authentication

- Login
- Logout
- Sessions
- Password hashing
- Middleware
- CSRF

PHASE 4 — RBAC

- Roles
- Permissions
- Role assignment
- Authorization middleware
- Permission checks

PHASE 5 — Admin UI

- Admin layout
- Sidebar
- Header
- Dashboard
- Reusable components
- Responsive layout
- Light/dark mode

PHASE 6 — Content

- Posts
- Pages
- Categories
- Tags
- Revisions
- Editor
- Publishing workflow

PHASE 7 — Media

- Upload
- Library
- Metadata
- Featured images
- Storage abstraction

PHASE 8 — Comments

- Submission
- Moderation
- Replies
- Spam handling

PHASE 9 — Appearance

- Theme manager
- Theme renderer
- Customizer
- Menus
- Widgets

PHASE 10 — Plugins

- Plugin manifest
- Registry
- Hooks
- Filters
- Plugin manager
- Settings
- Security validation

PHASE 11 — SEO

- Metadata
- Permalinks
- Sitemap
- Robots
- Redirects

PHASE 12 — Audit and System

- Audit logs
- Notifications
- System health
- Error logging
- Settings

PHASE 13 — REST API

- API authentication
- API tokens
- Content endpoints
- Rate limiting
- Webhooks

PHASE 14 — Production Readiness

- Security review
- Performance review
- Test coverage
- Backup and restore design
- Deployment documentation
- Monitoring
- Operational documentation

26. STARTER CODE REQUIREMENTS

Start by designing and providing the actual initial code for:

1. go.mod
2. cmd/server/main.go
3. internal/config/config.go
4. internal/database/postgres.go
5. internal/app/app.go
6. internal/middleware/request_id.go
7. internal/middleware/recovery.go
8. internal/health/handler.go
9. migrations/000001_initial_extensions.up.sql
10. migrations/000001_initial_extensions.down.sql

Then provide:

- Initial PostgreSQL schema design
- Configuration example
- Router initialization
- Graceful shutdown
- Database connection pooling
- Health check endpoint
- Basic error handling
- Structured logging

All source code must be complete enough to copy and paste.

Do not use unexplained pseudocode for core implementation.

If a dependency or package API is uncertain, state that it requires version verification instead of inventing an API.

27. CODE QUALITY RULES

Follow idiomatic Go.

Use:

- Explicit error handling
- Context propagation
- Dependency injection
- Small interfaces
- Clear naming
- Separation of concerns
- Structured logging
- Consistent formatting
- Documentation for exported APIs

Avoid:

- Giant handlers
- Business logic inside templates
- SQL queries inside handlers
- Global mutable state
- Hidden dependencies
- Overly complicated abstractions
- Unnecessary interfaces
- Premature microservices
- Duplicated business logic

Use transactions for multi-step operations that must be atomic.

28. RESPONSE FORMAT

For every implementation step, use this structure:

A. Objective

Explain what we are building.

B. Architecture

Explain how the component fits into NusaCMS.

C. Folder structure

Show the relevant directory tree.

D. Database design

Show the required schema and relationships.

E. Implementation

Provide complete code snippets.

For every code snippet:

- Show exact relative file path
- Show complete code
- Explain important sections
- Explain dependencies
- Identify integration points

F. Security considerations

Explain security risks and mitigations.

G. Manual verification

Explain how I can verify it myself in Termux.

H. Completion checklist

List what is complete and what remains.

I. Next step

Suggest the next logical implementation step.

29. IMPORTANT WORKFLOW

Do not implement all phases in a single response.

Start with PHASE 1.

First provide:

1. Product architecture overview.
2. Detailed WordPress-inspired feature map.
3. Complete folder structure.
4. Technology and dependency decisions.
5. Initial database architecture.
6. Initial code for Phase 1.

Then STOP and wait for my instruction.

When I say:

- "LANJUT" = Continue to the next logical implementation step.
- "REVISI" = Revise the current implementation.
- "DEBUG" = Analyze code or errors I provide.
- "REVIEW" = Perform a code review.
- "SECURITY AUDIT" = Review security.
- "DATABASE REVIEW" = Review schema and migrations.

Maintain consistency with all previously generated code.

Never arbitrarily rename packages, change architectural patterns, or redesign database tables without explaining the migration impact.

Keep a project progress summary at the end of every implementation response, including:

- Completed phases
- Current phase
- Remaining phases
- Important architectural decisions
- Files already provided
- Known issues

30. FINAL QUALITY TARGET

The final application must provide a WordPress-inspired CMS experience with:

- Professional admin dashboard
- Full content management
- Block editor
- Media library
- Authentication
- Granular RBAC
- Plugin ecosystem
- Theme ecosystem
- Theme customizer
- Navigation menus
- Widgets
- Comments
- SEO
- Audit logs
- REST API
- Security controls
- Responsive frontend
- PostgreSQL persistence
- Modular Go architecture

The result should be maintainable, secure, extensible, and production-oriented.

Do not sacrifice architectural quality for speed.

Do not execute commands or create files.

Everything must be delivered as code and documentation directly in the conversation.

---

BEGIN

Start NusaCMS development.

Begin with PHASE 1 — FOUNDATION.

Follow every instruction above strictly.