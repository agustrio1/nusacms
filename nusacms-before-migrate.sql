--
-- PostgreSQL database dump
--

\restrict iZmyjXwBMumArYewbbGUsfC72RB5hUutpQtL9KEQ6dMggDPntLlImTG5sORfc62

-- Dumped from database version 18.2
-- Dumped by pg_dump version 18.2

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: nusacms
--

-- *not* creating schema, since initdb creates it


ALTER SCHEMA public OWNER TO nusacms;

--
-- Name: citext; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public;


--
-- Name: EXTENSION citext; Type: COMMENT; Schema: -; Owner: 
--

COMMENT ON EXTENSION citext IS 'data type for case-insensitive character strings';


--
-- Name: pg_trgm; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;


--
-- Name: EXTENSION pg_trgm; Type: COMMENT; Schema: -; Owner: 
--

COMMENT ON EXTENSION pg_trgm IS 'text similarity measurement and index searching based on trigrams';


--
-- Name: pgcrypto; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;


--
-- Name: EXTENSION pgcrypto; Type: COMMENT; Schema: -; Owner: 
--

COMMENT ON EXTENSION pgcrypto IS 'cryptographic functions';


--
-- Name: prevent_category_cycle(); Type: FUNCTION; Schema: public; Owner: nusacms
--

CREATE FUNCTION public.prevent_category_cycle() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.parent_id IS NULL THEN
        RETURN NEW;
    END IF;

    IF EXISTS (
        WITH RECURSIVE ancestors (id, parent_id) AS (
            SELECT c.id, c.parent_id FROM categories c WHERE c.id = NEW.parent_id
            UNION
            SELECT c.id, c.parent_id
            FROM categories c JOIN ancestors a ON c.id = a.parent_id
        )
        SELECT 1 FROM ancestors WHERE id = NEW.id
    ) THEN
        RAISE EXCEPTION 'category hierarchy cycle detected'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;


ALTER FUNCTION public.prevent_category_cycle() OWNER TO nusacms;

--
-- Name: prevent_last_super_admin_removal(); Type: FUNCTION; Schema: public; Owner: nusacms
--

CREATE FUNCTION public.prevent_last_super_admin_removal() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    sa_id uuid;
BEGIN
    SELECT id INTO sa_id FROM roles WHERE slug = 'super-admin';

    IF sa_id IS NOT NULL AND OLD.role_id = sa_id THEN
        IF NOT EXISTS (
            SELECT 1 FROM user_roles
            WHERE role_id = sa_id AND user_id <> OLD.user_id
        ) THEN
            RAISE EXCEPTION 'cannot remove the last super admin'
                USING ERRCODE = 'restrict_violation';
        END IF;
    END IF;
    RETURN OLD;
END;
$$;


ALTER FUNCTION public.prevent_last_super_admin_removal() OWNER TO nusacms;

--
-- Name: prevent_page_cycle(); Type: FUNCTION; Schema: public; Owner: nusacms
--

CREATE FUNCTION public.prevent_page_cycle() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.parent_id IS NULL THEN
        RETURN NEW;
    END IF;

    IF EXISTS (
        WITH RECURSIVE ancestors (id, parent_id) AS (
            SELECT p.id, p.parent_id FROM pages p WHERE p.id = NEW.parent_id
            UNION
            SELECT p.id, p.parent_id
            FROM pages p JOIN ancestors a ON p.id = a.parent_id
        )
        SELECT 1 FROM ancestors WHERE id = NEW.id
    ) THEN
        RAISE EXCEPTION 'page hierarchy cycle detected'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;


ALTER FUNCTION public.prevent_page_cycle() OWNER TO nusacms;

--
-- Name: prevent_system_role_changes(); Type: FUNCTION; Schema: public; Owner: nusacms
--

CREATE FUNCTION public.prevent_system_role_changes() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.is_system THEN
            RAISE EXCEPTION 'system role % cannot be deleted', OLD.slug
                USING ERRCODE = 'restrict_violation';
        END IF;
        RETURN OLD;
    END IF;

    IF OLD.is_system AND (NEW.slug IS DISTINCT FROM OLD.slug
                          OR NEW.is_system IS DISTINCT FROM OLD.is_system) THEN
        RAISE EXCEPTION 'system role % cannot be renamed or demoted', OLD.slug
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;


ALTER FUNCTION public.prevent_system_role_changes() OWNER TO nusacms;

--
-- Name: set_updated_at(); Type: FUNCTION; Schema: public; Owner: u0_a650
--

CREATE FUNCTION public.set_updated_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;


ALTER FUNCTION public.set_updated_at() OWNER TO u0_a650;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: categories; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parent_id uuid,
    name text NOT NULL,
    slug public.citext NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    seo_title text,
    seo_description text,
    canonical_url text,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT categories_name_check CHECK (((char_length(btrim(name)) >= 1) AND (char_length(btrim(name)) <= 100))),
    CONSTRAINT categories_parent_not_self CHECK (((parent_id IS NULL) OR (parent_id <> id))),
    CONSTRAINT categories_slug_check CHECK ((slug OPERATOR(public.~) '^[a-z0-9]+(-[a-z0-9]+)*$'::public.citext))
);


ALTER TABLE public.categories OWNER TO nusacms;

--
-- Name: email_verification_tokens; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.email_verification_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    email public.citext NOT NULL,
    token_hash bytea NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT email_verification_tokens_expiry_check CHECK ((expires_at > created_at)),
    CONSTRAINT email_verification_tokens_hash_len CHECK ((octet_length(token_hash) = 32))
);


ALTER TABLE public.email_verification_tokens OWNER TO nusacms;

--
-- Name: login_attempts; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.login_attempts (
    id bigint NOT NULL,
    identifier public.citext NOT NULL,
    user_id uuid,
    ip_address inet NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    success boolean NOT NULL,
    failure_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.login_attempts OWNER TO nusacms;

--
-- Name: login_attempts_id_seq; Type: SEQUENCE; Schema: public; Owner: nusacms
--

ALTER TABLE public.login_attempts ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.login_attempts_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: media; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.media (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    folder_id uuid,
    uploaded_by uuid,
    storage_driver text DEFAULT 'local'::text NOT NULL,
    storage_key text NOT NULL,
    original_filename text NOT NULL,
    mime_type text NOT NULL,
    extension text NOT NULL,
    size_bytes bigint NOT NULL,
    checksum_sha256 character(64) NOT NULL,
    width integer,
    height integer,
    title text DEFAULT ''::text NOT NULL,
    alt_text text DEFAULT ''::text NOT NULL,
    caption text DEFAULT ''::text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT media_checksum_check CHECK ((checksum_sha256 ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT media_dimensions_check CHECK ((((width IS NULL) OR (width > 0)) AND ((height IS NULL) OR (height > 0)))),
    CONSTRAINT media_extension_check CHECK ((extension ~ '^[a-z0-9]{1,10}$'::text)),
    CONSTRAINT media_extension_not_executable CHECK ((extension <> ALL (ARRAY['php'::text, 'phtml'::text, 'phar'::text, 'exe'::text, 'dll'::text, 'sh'::text, 'bat'::text, 'cmd'::text, 'com'::text, 'msi'::text, 'jar'::text, 'cgi'::text, 'pl'::text, 'py'::text, 'html'::text, 'htm'::text]))),
    CONSTRAINT media_metadata_check CHECK ((jsonb_typeof(metadata) = 'object'::text)),
    CONSTRAINT media_size_check CHECK ((size_bytes > 0)),
    CONSTRAINT media_storage_key_check CHECK ((storage_key !~ '(^/|\.\.|\\)'::text))
);


ALTER TABLE public.media OWNER TO nusacms;

--
-- Name: media_folders; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.media_folders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parent_id uuid,
    name text NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT media_folders_name_check CHECK (((char_length(btrim(name)) >= 1) AND (char_length(btrim(name)) <= 100))),
    CONSTRAINT media_folders_parent_not_self CHECK (((parent_id IS NULL) OR (parent_id <> id)))
);


ALTER TABLE public.media_folders OWNER TO nusacms;

--
-- Name: page_revisions; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.page_revisions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    page_id uuid NOT NULL,
    revision_number integer NOT NULL,
    author_id uuid,
    title text NOT NULL,
    content jsonb DEFAULT '[]'::jsonb NOT NULL,
    meta jsonb DEFAULT '{}'::jsonb NOT NULL,
    is_autosave boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT page_revisions_content_check CHECK ((jsonb_typeof(content) = 'array'::text)),
    CONSTRAINT page_revisions_number_check CHECK ((revision_number > 0))
);


ALTER TABLE public.page_revisions OWNER TO nusacms;

--
-- Name: pages; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.pages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parent_id uuid,
    author_id uuid NOT NULL,
    title text NOT NULL,
    slug public.citext NOT NULL,
    template text DEFAULT 'default'::text NOT NULL,
    menu_order integer DEFAULT 0 NOT NULL,
    content jsonb DEFAULT '[]'::jsonb NOT NULL,
    content_html text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    status_before_trash text,
    featured_media_id uuid,
    seo_title text,
    seo_description text,
    canonical_url text,
    meta jsonb DEFAULT '{}'::jsonb NOT NULL,
    published_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    search_vector tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig, title)) STORED,
    CONSTRAINT pages_content_check CHECK ((jsonb_typeof(content) = 'array'::text)),
    CONSTRAINT pages_meta_check CHECK ((jsonb_typeof(meta) = 'object'::text)),
    CONSTRAINT pages_parent_not_self CHECK (((parent_id IS NULL) OR (parent_id <> id))),
    CONSTRAINT pages_publish_date_check CHECK (((status <> 'published'::text) OR (published_at IS NOT NULL))),
    CONSTRAINT pages_slug_check CHECK ((slug OPERATOR(public.~) '^[a-z0-9]+(-[a-z0-9]+)*$'::public.citext)),
    CONSTRAINT pages_status_before_trash_check CHECK (((status_before_trash IS NULL) OR (status_before_trash = ANY (ARRAY['draft'::text, 'published'::text])))),
    CONSTRAINT pages_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'trashed'::text]))),
    CONSTRAINT pages_template_check CHECK ((template ~ '^[a-z0-9_-]{1,60}$'::text)),
    CONSTRAINT pages_title_check CHECK (((char_length(btrim(title)) >= 1) AND (char_length(btrim(title)) <= 200))),
    CONSTRAINT pages_trash_consistency CHECK (((status = 'trashed'::text) = (deleted_at IS NOT NULL)))
);


ALTER TABLE public.pages OWNER TO nusacms;

--
-- Name: password_reset_tokens; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.password_reset_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash bytea NOT NULL,
    requested_ip inet,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT password_reset_tokens_expiry_check CHECK ((expires_at > created_at)),
    CONSTRAINT password_reset_tokens_hash_len CHECK ((octet_length(token_hash) = 32))
);


ALTER TABLE public.password_reset_tokens OWNER TO nusacms;

--
-- Name: permissions; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.permissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    key text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    group_name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT permissions_key_check CHECK ((key ~ '^[a-z0-9_]+\.[a-z0-9_]+$'::text))
);


ALTER TABLE public.permissions OWNER TO nusacms;

--
-- Name: post_categories; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.post_categories (
    post_id uuid NOT NULL,
    category_id uuid NOT NULL,
    is_primary boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.post_categories OWNER TO nusacms;

--
-- Name: post_revisions; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.post_revisions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    post_id uuid NOT NULL,
    revision_number integer NOT NULL,
    author_id uuid,
    title text NOT NULL,
    excerpt text DEFAULT ''::text NOT NULL,
    content jsonb DEFAULT '[]'::jsonb NOT NULL,
    meta jsonb DEFAULT '{}'::jsonb NOT NULL,
    is_autosave boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT post_revisions_content_check CHECK ((jsonb_typeof(content) = 'array'::text)),
    CONSTRAINT post_revisions_number_check CHECK ((revision_number > 0))
);


ALTER TABLE public.post_revisions OWNER TO nusacms;

--
-- Name: post_tags; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.post_tags (
    post_id uuid NOT NULL,
    tag_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.post_tags OWNER TO nusacms;

--
-- Name: posts; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.posts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    author_id uuid NOT NULL,
    title text NOT NULL,
    slug public.citext NOT NULL,
    excerpt text DEFAULT ''::text NOT NULL,
    content jsonb DEFAULT '[]'::jsonb NOT NULL,
    content_html text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    status_before_trash text,
    is_featured boolean DEFAULT false NOT NULL,
    is_sticky boolean DEFAULT false NOT NULL,
    allow_comments boolean DEFAULT true NOT NULL,
    featured_media_id uuid,
    seo_title text,
    seo_description text,
    canonical_url text,
    meta jsonb DEFAULT '{}'::jsonb NOT NULL,
    published_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    search_vector tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig, ((title || ' '::text) || excerpt))) STORED,
    CONSTRAINT posts_content_check CHECK ((jsonb_typeof(content) = 'array'::text)),
    CONSTRAINT posts_meta_check CHECK ((jsonb_typeof(meta) = 'object'::text)),
    CONSTRAINT posts_publish_date_check CHECK (((status <> ALL (ARRAY['scheduled'::text, 'published'::text])) OR (published_at IS NOT NULL))),
    CONSTRAINT posts_slug_check CHECK ((slug OPERATOR(public.~) '^[a-z0-9]+(-[a-z0-9]+)*$'::public.citext)),
    CONSTRAINT posts_status_before_trash_check CHECK (((status_before_trash IS NULL) OR (status_before_trash = ANY (ARRAY['draft'::text, 'pending'::text, 'scheduled'::text, 'published'::text, 'archived'::text])))),
    CONSTRAINT posts_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'pending'::text, 'scheduled'::text, 'published'::text, 'archived'::text, 'trashed'::text]))),
    CONSTRAINT posts_title_check CHECK (((char_length(btrim(title)) >= 1) AND (char_length(btrim(title)) <= 200))),
    CONSTRAINT posts_trash_consistency CHECK (((status = 'trashed'::text) = (deleted_at IS NOT NULL)))
);


ALTER TABLE public.posts OWNER TO nusacms;

--
-- Name: role_permissions; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.role_permissions (
    role_id uuid NOT NULL,
    permission_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.role_permissions OWNER TO nusacms;

--
-- Name: roles; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug public.citext NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    is_system boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT roles_name_check CHECK (((char_length(btrim(name)) >= 1) AND (char_length(btrim(name)) <= 60))),
    CONSTRAINT roles_slug_check CHECK ((slug OPERATOR(public.~) '^[a-z0-9]+(-[a-z0-9]+)*$'::public.citext))
);


ALTER TABLE public.roles OWNER TO nusacms;

--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.schema_migrations (
    version bigint NOT NULL,
    dirty boolean NOT NULL
);


ALTER TABLE public.schema_migrations OWNER TO nusacms;

--
-- Name: sessions; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash bytea NOT NULL,
    csrf_secret bytea NOT NULL,
    ip_address inet,
    user_agent text DEFAULT ''::text NOT NULL,
    remember_me boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    rotated_at timestamp with time zone,
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    CONSTRAINT sessions_expiry_check CHECK ((expires_at > created_at)),
    CONSTRAINT sessions_token_hash_len CHECK ((octet_length(token_hash) = 32))
);


ALTER TABLE public.sessions OWNER TO nusacms;

--
-- Name: tags; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.tags (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name public.citext NOT NULL,
    slug public.citext NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    seo_title text,
    seo_description text,
    canonical_url text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tags_name_check CHECK (((char_length(btrim((name)::text)) >= 1) AND (char_length(btrim((name)::text)) <= 60))),
    CONSTRAINT tags_slug_check CHECK ((slug OPERATOR(public.~) '^[a-z0-9]+(-[a-z0-9]+)*$'::public.citext))
);


ALTER TABLE public.tags OWNER TO nusacms;

--
-- Name: user_roles; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.user_roles (
    user_id uuid NOT NULL,
    role_id uuid NOT NULL,
    assigned_by uuid,
    assigned_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.user_roles OWNER TO nusacms;

--
-- Name: users; Type: TABLE; Schema: public; Owner: nusacms
--

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    email public.citext NOT NULL,
    username public.citext NOT NULL,
    display_name text NOT NULL,
    password_hash text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    email_verified_at timestamp with time zone,
    bio text DEFAULT ''::text NOT NULL,
    avatar_url text,
    locale text DEFAULT 'id'::text NOT NULL,
    timezone text DEFAULT 'Asia/Jakarta'::text NOT NULL,
    two_factor_enabled boolean DEFAULT false NOT NULL,
    two_factor_secret bytea,
    failed_login_count integer DEFAULT 0 NOT NULL,
    locked_until timestamp with time zone,
    last_login_at timestamp with time zone,
    last_login_ip inet,
    password_changed_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT users_display_name_check CHECK (((char_length(btrim(display_name)) >= 1) AND (char_length(btrim(display_name)) <= 100))),
    CONSTRAINT users_email_check CHECK ((POSITION(('@'::text) IN ((email)::text)) > 1)),
    CONSTRAINT users_failed_login_count_check CHECK ((failed_login_count >= 0)),
    CONSTRAINT users_status_check CHECK ((status = ANY (ARRAY['active'::text, 'pending'::text, 'suspended'::text]))),
    CONSTRAINT users_username_check CHECK ((username OPERATOR(public.~) '^[a-z0-9_.-]{3,40}$'::public.citext))
);


ALTER TABLE public.users OWNER TO nusacms;

--
-- Data for Name: categories; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.categories (id, parent_id, name, slug, description, seo_title, seo_description, canonical_url, sort_order, created_at, updated_at) FROM stdin;
\.


--
-- Data for Name: email_verification_tokens; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.email_verification_tokens (id, user_id, email, token_hash, expires_at, used_at, created_at) FROM stdin;
\.


--
-- Data for Name: login_attempts; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.login_attempts (id, identifier, user_id, ip_address, user_agent, success, failure_reason, created_at) FROM stdin;
\.


--
-- Data for Name: media; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.media (id, folder_id, uploaded_by, storage_driver, storage_key, original_filename, mime_type, extension, size_bytes, checksum_sha256, width, height, title, alt_text, caption, description, metadata, created_at, updated_at, deleted_at) FROM stdin;
\.


--
-- Data for Name: media_folders; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.media_folders (id, parent_id, name, created_by, created_at, updated_at) FROM stdin;
\.


--
-- Data for Name: page_revisions; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.page_revisions (id, page_id, revision_number, author_id, title, content, meta, is_autosave, created_at) FROM stdin;
\.


--
-- Data for Name: pages; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.pages (id, parent_id, author_id, title, slug, template, menu_order, content, content_html, status, status_before_trash, featured_media_id, seo_title, seo_description, canonical_url, meta, published_at, created_at, updated_at, deleted_at) FROM stdin;
\.


--
-- Data for Name: password_reset_tokens; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.password_reset_tokens (id, user_id, token_hash, requested_ip, expires_at, used_at, created_at) FROM stdin;
\.


--
-- Data for Name: permissions; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.permissions (id, key, description, group_name, created_at) FROM stdin;
\.


--
-- Data for Name: post_categories; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.post_categories (post_id, category_id, is_primary, created_at) FROM stdin;
\.


--
-- Data for Name: post_revisions; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.post_revisions (id, post_id, revision_number, author_id, title, excerpt, content, meta, is_autosave, created_at) FROM stdin;
\.


--
-- Data for Name: post_tags; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.post_tags (post_id, tag_id, created_at) FROM stdin;
\.


--
-- Data for Name: posts; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.posts (id, author_id, title, slug, excerpt, content, content_html, status, status_before_trash, is_featured, is_sticky, allow_comments, featured_media_id, seo_title, seo_description, canonical_url, meta, published_at, created_at, updated_at, deleted_at) FROM stdin;
\.


--
-- Data for Name: role_permissions; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.role_permissions (role_id, permission_id, created_at) FROM stdin;
\.


--
-- Data for Name: roles; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.roles (id, slug, name, description, is_system, created_at, updated_at) FROM stdin;
\.


--
-- Data for Name: schema_migrations; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.schema_migrations (version, dirty) FROM stdin;
1	t
\.


--
-- Data for Name: sessions; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.sessions (id, user_id, token_hash, csrf_secret, ip_address, user_agent, remember_me, created_at, last_seen_at, rotated_at, expires_at, revoked_at) FROM stdin;
\.


--
-- Data for Name: tags; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.tags (id, name, slug, description, seo_title, seo_description, canonical_url, created_at, updated_at) FROM stdin;
\.


--
-- Data for Name: user_roles; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.user_roles (user_id, role_id, assigned_by, assigned_at) FROM stdin;
\.


--
-- Data for Name: users; Type: TABLE DATA; Schema: public; Owner: nusacms
--

COPY public.users (id, email, username, display_name, password_hash, status, email_verified_at, bio, avatar_url, locale, timezone, two_factor_enabled, two_factor_secret, failed_login_count, locked_until, last_login_at, last_login_ip, password_changed_at, created_at, updated_at, deleted_at) FROM stdin;
\.


--
-- Name: login_attempts_id_seq; Type: SEQUENCE SET; Schema: public; Owner: nusacms
--

SELECT pg_catalog.setval('public.login_attempts_id_seq', 1, false);


--
-- Name: categories categories_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.categories
    ADD CONSTRAINT categories_pkey PRIMARY KEY (id);


--
-- Name: categories categories_slug_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.categories
    ADD CONSTRAINT categories_slug_key UNIQUE (slug);


--
-- Name: email_verification_tokens email_verification_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.email_verification_tokens
    ADD CONSTRAINT email_verification_tokens_pkey PRIMARY KEY (id);


--
-- Name: login_attempts login_attempts_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.login_attempts
    ADD CONSTRAINT login_attempts_pkey PRIMARY KEY (id);


--
-- Name: media_folders media_folders_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media_folders
    ADD CONSTRAINT media_folders_pkey PRIMARY KEY (id);


--
-- Name: media media_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media
    ADD CONSTRAINT media_pkey PRIMARY KEY (id);


--
-- Name: media media_storage_unique; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media
    ADD CONSTRAINT media_storage_unique UNIQUE (storage_driver, storage_key);


--
-- Name: page_revisions page_revisions_number_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.page_revisions
    ADD CONSTRAINT page_revisions_number_key UNIQUE (page_id, revision_number);


--
-- Name: page_revisions page_revisions_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.page_revisions
    ADD CONSTRAINT page_revisions_pkey PRIMARY KEY (id);


--
-- Name: pages pages_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_pkey PRIMARY KEY (id);


--
-- Name: pages pages_slug_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_slug_key UNIQUE (slug);


--
-- Name: password_reset_tokens password_reset_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.password_reset_tokens
    ADD CONSTRAINT password_reset_tokens_pkey PRIMARY KEY (id);


--
-- Name: permissions permissions_key_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_key_key UNIQUE (key);


--
-- Name: permissions permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_pkey PRIMARY KEY (id);


--
-- Name: post_categories post_categories_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_categories
    ADD CONSTRAINT post_categories_pkey PRIMARY KEY (post_id, category_id);


--
-- Name: post_revisions post_revisions_number_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_revisions
    ADD CONSTRAINT post_revisions_number_key UNIQUE (post_id, revision_number);


--
-- Name: post_revisions post_revisions_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_revisions
    ADD CONSTRAINT post_revisions_pkey PRIMARY KEY (id);


--
-- Name: post_tags post_tags_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_tags
    ADD CONSTRAINT post_tags_pkey PRIMARY KEY (post_id, tag_id);


--
-- Name: posts posts_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_pkey PRIMARY KEY (id);


--
-- Name: posts posts_slug_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_slug_key UNIQUE (slug);


--
-- Name: role_permissions role_permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_pkey PRIMARY KEY (role_id, permission_id);


--
-- Name: roles roles_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_pkey PRIMARY KEY (id);


--
-- Name: roles roles_slug_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_slug_key UNIQUE (slug);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: sessions sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (id);


--
-- Name: tags tags_name_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_name_key UNIQUE (name);


--
-- Name: tags tags_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_pkey PRIMARY KEY (id);


--
-- Name: tags tags_slug_key; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_slug_key UNIQUE (slug);


--
-- Name: user_roles user_roles_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_pkey PRIMARY KEY (user_id, role_id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: categories_parent_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX categories_parent_id_idx ON public.categories USING btree (parent_id);


--
-- Name: email_verification_tokens_expires_at_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX email_verification_tokens_expires_at_idx ON public.email_verification_tokens USING btree (expires_at);


--
-- Name: email_verification_tokens_hash_key; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX email_verification_tokens_hash_key ON public.email_verification_tokens USING btree (token_hash);


--
-- Name: email_verification_tokens_user_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX email_verification_tokens_user_id_idx ON public.email_verification_tokens USING btree (user_id);


--
-- Name: login_attempts_identifier_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX login_attempts_identifier_idx ON public.login_attempts USING btree (identifier, created_at DESC);


--
-- Name: login_attempts_ip_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX login_attempts_ip_idx ON public.login_attempts USING btree (ip_address, created_at DESC);


--
-- Name: login_attempts_user_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX login_attempts_user_id_idx ON public.login_attempts USING btree (user_id) WHERE (user_id IS NOT NULL);


--
-- Name: media_checksum_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_checksum_idx ON public.media USING btree (checksum_sha256);


--
-- Name: media_created_at_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_created_at_idx ON public.media USING btree (created_at DESC) WHERE (deleted_at IS NULL);


--
-- Name: media_filename_trgm_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_filename_trgm_idx ON public.media USING gin (original_filename public.gin_trgm_ops);


--
-- Name: media_folder_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_folder_id_idx ON public.media USING btree (folder_id) WHERE (deleted_at IS NULL);


--
-- Name: media_folders_parent_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_folders_parent_id_idx ON public.media_folders USING btree (parent_id);


--
-- Name: media_folders_unique_name_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX media_folders_unique_name_idx ON public.media_folders USING btree (COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));


--
-- Name: media_mime_type_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_mime_type_idx ON public.media USING btree (mime_type) WHERE (deleted_at IS NULL);


--
-- Name: media_title_trgm_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_title_trgm_idx ON public.media USING gin (title public.gin_trgm_ops);


--
-- Name: media_uploaded_by_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX media_uploaded_by_idx ON public.media USING btree (uploaded_by);


--
-- Name: page_revisions_author_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX page_revisions_author_id_idx ON public.page_revisions USING btree (author_id) WHERE (author_id IS NOT NULL);


--
-- Name: page_revisions_page_created_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX page_revisions_page_created_idx ON public.page_revisions USING btree (page_id, created_at DESC);


--
-- Name: pages_author_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX pages_author_id_idx ON public.pages USING btree (author_id);


--
-- Name: pages_featured_media_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX pages_featured_media_id_idx ON public.pages USING btree (featured_media_id) WHERE (featured_media_id IS NOT NULL);


--
-- Name: pages_parent_order_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX pages_parent_order_idx ON public.pages USING btree (parent_id, menu_order);


--
-- Name: pages_search_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX pages_search_idx ON public.pages USING gin (search_vector);


--
-- Name: pages_status_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX pages_status_idx ON public.pages USING btree (status, created_at DESC);


--
-- Name: pages_title_trgm_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX pages_title_trgm_idx ON public.pages USING gin (title public.gin_trgm_ops);


--
-- Name: password_reset_tokens_expires_at_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX password_reset_tokens_expires_at_idx ON public.password_reset_tokens USING btree (expires_at);


--
-- Name: password_reset_tokens_hash_key; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX password_reset_tokens_hash_key ON public.password_reset_tokens USING btree (token_hash);


--
-- Name: password_reset_tokens_user_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX password_reset_tokens_user_id_idx ON public.password_reset_tokens USING btree (user_id);


--
-- Name: permissions_group_name_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX permissions_group_name_idx ON public.permissions USING btree (group_name);


--
-- Name: post_categories_category_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX post_categories_category_id_idx ON public.post_categories USING btree (category_id);


--
-- Name: post_categories_one_primary_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX post_categories_one_primary_idx ON public.post_categories USING btree (post_id) WHERE is_primary;


--
-- Name: post_revisions_author_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX post_revisions_author_id_idx ON public.post_revisions USING btree (author_id) WHERE (author_id IS NOT NULL);


--
-- Name: post_revisions_post_created_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX post_revisions_post_created_idx ON public.post_revisions USING btree (post_id, created_at DESC);


--
-- Name: post_tags_tag_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX post_tags_tag_id_idx ON public.post_tags USING btree (tag_id);


--
-- Name: posts_author_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_author_id_idx ON public.posts USING btree (author_id);


--
-- Name: posts_featured_media_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_featured_media_id_idx ON public.posts USING btree (featured_media_id) WHERE (featured_media_id IS NOT NULL);


--
-- Name: posts_published_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_published_idx ON public.posts USING btree (published_at DESC) WHERE (status = 'published'::text);


--
-- Name: posts_scheduled_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_scheduled_idx ON public.posts USING btree (published_at) WHERE (status = 'scheduled'::text);


--
-- Name: posts_search_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_search_idx ON public.posts USING gin (search_vector);


--
-- Name: posts_status_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_status_idx ON public.posts USING btree (status, created_at DESC);


--
-- Name: posts_sticky_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_sticky_idx ON public.posts USING btree (published_at DESC) WHERE ((status = 'published'::text) AND is_sticky);


--
-- Name: posts_title_trgm_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX posts_title_trgm_idx ON public.posts USING gin (title public.gin_trgm_ops);


--
-- Name: role_permissions_permission_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX role_permissions_permission_id_idx ON public.role_permissions USING btree (permission_id);


--
-- Name: sessions_expires_at_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX sessions_expires_at_idx ON public.sessions USING btree (expires_at);


--
-- Name: sessions_token_hash_key; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX sessions_token_hash_key ON public.sessions USING btree (token_hash);


--
-- Name: sessions_user_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX sessions_user_id_idx ON public.sessions USING btree (user_id) WHERE (revoked_at IS NULL);


--
-- Name: user_roles_role_id_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX user_roles_role_id_idx ON public.user_roles USING btree (role_id);


--
-- Name: users_created_at_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX users_created_at_idx ON public.users USING btree (created_at DESC);


--
-- Name: users_email_key; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX users_email_key ON public.users USING btree (email) WHERE (deleted_at IS NULL);


--
-- Name: users_status_idx; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE INDEX users_status_idx ON public.users USING btree (status) WHERE (deleted_at IS NULL);


--
-- Name: users_username_key; Type: INDEX; Schema: public; Owner: nusacms
--

CREATE UNIQUE INDEX users_username_key ON public.users USING btree (username) WHERE (deleted_at IS NULL);


--
-- Name: categories categories_prevent_cycle; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER categories_prevent_cycle BEFORE INSERT OR UPDATE OF parent_id ON public.categories FOR EACH ROW EXECUTE FUNCTION public.prevent_category_cycle();


--
-- Name: categories categories_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER categories_set_updated_at BEFORE UPDATE ON public.categories FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: media_folders media_folders_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER media_folders_set_updated_at BEFORE UPDATE ON public.media_folders FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: media media_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER media_set_updated_at BEFORE UPDATE ON public.media FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: pages pages_prevent_cycle; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER pages_prevent_cycle BEFORE INSERT OR UPDATE OF parent_id ON public.pages FOR EACH ROW EXECUTE FUNCTION public.prevent_page_cycle();


--
-- Name: pages pages_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER pages_set_updated_at BEFORE UPDATE ON public.pages FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: posts posts_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER posts_set_updated_at BEFORE UPDATE ON public.posts FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: roles roles_protect_system; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER roles_protect_system BEFORE DELETE OR UPDATE ON public.roles FOR EACH ROW EXECUTE FUNCTION public.prevent_system_role_changes();


--
-- Name: roles roles_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER roles_set_updated_at BEFORE UPDATE ON public.roles FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: tags tags_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER tags_set_updated_at BEFORE UPDATE ON public.tags FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: user_roles user_roles_protect_last_super_admin; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER user_roles_protect_last_super_admin BEFORE DELETE ON public.user_roles FOR EACH ROW EXECUTE FUNCTION public.prevent_last_super_admin_removal();


--
-- Name: users users_set_updated_at; Type: TRIGGER; Schema: public; Owner: nusacms
--

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: categories categories_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.categories
    ADD CONSTRAINT categories_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.categories(id) ON DELETE SET NULL;


--
-- Name: email_verification_tokens email_verification_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.email_verification_tokens
    ADD CONSTRAINT email_verification_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: login_attempts login_attempts_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.login_attempts
    ADD CONSTRAINT login_attempts_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: media media_folder_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media
    ADD CONSTRAINT media_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES public.media_folders(id) ON DELETE SET NULL;


--
-- Name: media_folders media_folders_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media_folders
    ADD CONSTRAINT media_folders_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: media_folders media_folders_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media_folders
    ADD CONSTRAINT media_folders_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.media_folders(id) ON DELETE SET NULL;


--
-- Name: media media_uploaded_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.media
    ADD CONSTRAINT media_uploaded_by_fkey FOREIGN KEY (uploaded_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: page_revisions page_revisions_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.page_revisions
    ADD CONSTRAINT page_revisions_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: page_revisions page_revisions_page_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.page_revisions
    ADD CONSTRAINT page_revisions_page_id_fkey FOREIGN KEY (page_id) REFERENCES public.pages(id) ON DELETE CASCADE;


--
-- Name: pages pages_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE RESTRICT;


--
-- Name: pages pages_featured_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_featured_media_id_fkey FOREIGN KEY (featured_media_id) REFERENCES public.media(id) ON DELETE SET NULL;


--
-- Name: pages pages_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.pages(id) ON DELETE SET NULL;


--
-- Name: password_reset_tokens password_reset_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.password_reset_tokens
    ADD CONSTRAINT password_reset_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: post_categories post_categories_category_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_categories
    ADD CONSTRAINT post_categories_category_id_fkey FOREIGN KEY (category_id) REFERENCES public.categories(id) ON DELETE CASCADE;


--
-- Name: post_categories post_categories_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_categories
    ADD CONSTRAINT post_categories_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;


--
-- Name: post_revisions post_revisions_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_revisions
    ADD CONSTRAINT post_revisions_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: post_revisions post_revisions_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_revisions
    ADD CONSTRAINT post_revisions_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;


--
-- Name: post_tags post_tags_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_tags
    ADD CONSTRAINT post_tags_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;


--
-- Name: post_tags post_tags_tag_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.post_tags
    ADD CONSTRAINT post_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES public.tags(id) ON DELETE CASCADE;


--
-- Name: posts posts_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE RESTRICT;


--
-- Name: posts posts_featured_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_featured_media_id_fkey FOREIGN KEY (featured_media_id) REFERENCES public.media(id) ON DELETE SET NULL;


--
-- Name: role_permissions role_permissions_permission_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES public.permissions(id) ON DELETE CASCADE;


--
-- Name: role_permissions role_permissions_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;


--
-- Name: sessions sessions_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: user_roles user_roles_assigned_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_assigned_by_fkey FOREIGN KEY (assigned_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: user_roles user_roles_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE RESTRICT;


--
-- Name: user_roles user_roles_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: nusacms
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict iZmyjXwBMumArYewbbGUsfC72RB5hUutpQtL9KEQ6dMggDPntLlImTG5sORfc62

