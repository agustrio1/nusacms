(function () {
  const THEME_KEY = "nusa-theme";
  const SIDEBAR_KEY = "nusa-sidebar";
  const media = window.matchMedia("(prefers-color-scheme: dark)");

  const read = (key, fallback) => {
    try {
      return localStorage.getItem(key) || fallback;
    } catch (e) {
      return fallback;
    }
  };

  const write = (key, value) => {
    try {
      localStorage.setItem(key, value);
    } catch (e) {
      /* ignore: preference just won't persist */
    }
  };

  const isDark = (mode) => mode === "dark" || (mode === "system" && media.matches);

  const applyTheme = (mode) => {
    const root = document.documentElement;
    root.classList.toggle("dark", isDark(mode));
    root.dataset.theme = mode;
  };

  // Setiap request HTMX membawa token CSRF dari <meta name="csrf-token">.
  document.addEventListener("htmx:configRequest", (event) => {
    const meta = document.querySelector('meta[name="csrf-token"]');
    if (meta && meta.content) {
      event.detail.headers["X-CSRF-Token"] = meta.content;
    }
  });

  document.addEventListener("alpine:init", () => {
    // Theme switcher: mode is "light", "dark" or "system".
    Alpine.data("themeToggle", () => ({
      mode: read(THEME_KEY, "system"),
      dark: isDark(read(THEME_KEY, "system")),

      get isLightMode() {
        return this.mode === "light";
      },
      get isDarkMode() {
        return this.mode === "dark";
      },
      get isSystemMode() {
        return this.mode === "system";
      },

      init() {
        media.addEventListener("change", () => {
          if (this.mode === "system") {
            this.sync();
          }
        });
      },

      sync() {
        applyTheme(this.mode);
        this.dark = isDark(this.mode);
      },

      set(mode) {
        this.mode = mode;
        write(THEME_KEY, mode);
        this.sync();
      },

      setLight() {
        this.set("light");
      },
      setDark() {
        this.set("dark");
      },
      setSystem() {
        this.set("system");
      },
      toggle() {
        this.set(this.dark ? "light" : "dark");
      },
    }));

    // Admin shell: collapsible sidebar (desktop) and drawer (mobile).
    // The collapsed state lives on <html data-sidebar>, so CSS can react to
    // it before Alpine starts (see theme-init.js).
    Alpine.data("adminShell", () => ({
      collapsed: document.documentElement.dataset.sidebar === "collapsed",
      mobileOpen: false,

      toggleCollapsed() {
        this.collapsed = !this.collapsed;
        const state = this.collapsed ? "collapsed" : "expanded";
        document.documentElement.dataset.sidebar = state;
        write(SIDEBAR_KEY, state);
      },
      openMobile() {
        this.mobileOpen = true;
      },
      closeMobile() {
        this.mobileOpen = false;
      },
    }));

    // Sidebar group: starts open when it contains the current page.
    Alpine.data("navGroup", () => ({
      open: false,
      init() {
        this.open = this.$el.dataset.open === "true";
      },
      toggle() {
        this.open = !this.open;
      },
    }));

    // Dropdown menu (profile, notifications, quick create).
    Alpine.data("dropdown", () => ({
      open: false,
      toggle() {
        this.open = !this.open;
      },
      close() {
        this.open = false;
      },
    }));

    // Modal dialog.
    Alpine.data("modal", () => ({
      open: false,
      show() {
        this.open = true;
      },
      hide() {
        this.open = false;
      },
    }));
  });
})();