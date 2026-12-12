namespace I18n {
  type Language = "zh-CN" | "zh-TW" | "en";
  type Theme = "system" | "light" | "dark";
  const languageKey = "multistream.language";
  const themeKey = "multistream.theme";

  function saved(key: string) {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  }
  function store(key: string, value: string) {
    try {
      localStorage.setItem(key, value);
      return true;
    } catch {
      return false;
    }
  }
  function choice<T extends string>(
    value: string | null,
    options: readonly T[],
    fallback: T,
  ): T {
    return options.includes(value as T) ? (value as T) : fallback;
  }
  const language = choice<Language>(
    saved(languageKey),
    ["zh-CN", "zh-TW", "en"],
    "zh-CN",
  );
  let theme = choice<Theme>(
    saved(themeKey),
    ["system", "light", "dark"],
    "system",
  );
  const prefersDark = matchMedia("(prefers-color-scheme: dark)");

  // Only UI-owned text and known application diagnostics go through this lookup.
  // Incoming messages, profile names, credentials and other user values bypass it.
  export function t(key: string): string {
    const catalog =
      language === "en"
        ? englishCatalog
        : language === "zh-TW"
          ? traditionalCatalog
          : undefined;
    if (catalog && Object.prototype.hasOwnProperty.call(catalog, key))
      return catalog[key];
    const plain = key.replace(/：(?:operator action required|chat ended)$/, "");
    return catalog && Object.prototype.hasOwnProperty.call(catalog, plain)
      ? catalog[plain]
      : plain;
  }
  export function f(key: string, ...args: unknown[]): string {
    return t(key).replace(/\{(\d+)\}/g, (placeholder, index) =>
      Number(index) < args.length ? String(args[Number(index)]) : placeholder,
    );
  }
  function applyTheme() {
    document.documentElement.dataset.theme =
      theme === "system" ? (prefersDark.matches ? "dark" : "light") : theme;
    document.dispatchEvent(new Event("console-theme-changed"));
  }
  function picker(
    label: string,
    id: string,
    options: [string, string][],
    selected: string,
  ) {
    const wrapper = document.createElement("label");
    wrapper.className = "console-preference";
    const caption = document.createElement("span");
    caption.textContent = t(label);
    const select = document.createElement("select");
    select.id = id;
    for (const [value, description] of options)
      select.add(new Option(description, value));
    select.value = selected;
    select.title = t(label);
    wrapper.append(caption, select);
    document.querySelector(".top-tools")?.prepend(wrapper);
    return select;
  }

  // The script runs before app.js builds any dynamic content into the shell.
  document.documentElement.lang = language;
  document.title = t(document.title);
  for (const root of document.querySelectorAll(
    ".mast, main, #settings, #preferences, #nav-drawer, .skip-link",
  )) {
    if (root.hasAttribute("aria-label"))
      root.setAttribute("aria-label", t(root.getAttribute("aria-label")!));
    const tree = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = tree.nextNode(); n; n = tree.nextNode()) {
      const original = n.textContent?.trim();
      if (original) n.textContent = t(original);
    }
    for (const item of root.querySelectorAll("[aria-label]")) {
      item.setAttribute("aria-label", t(item.getAttribute("aria-label")!));
    }
    for (const item of root.querySelectorAll<HTMLElement>("[title]"))
      item.title = t(item.title);
  }
  const appearance = picker(
    "控制台外观",
    "console-theme",
    [
      ["system", t("跟随系统")],
      ["light", t("浅色")],
      ["dark", t("深色")],
    ],
    theme,
  );
  appearance.onchange = () => {
    theme = choice<Theme>(
      appearance.value,
      ["system", "light", "dark"],
      "system",
    );
    store(themeKey, theme);
    applyTheme();
  };
  const locale = picker(
    "界面语言",
    "console-language",
    [
      ["zh-CN", "简体中文"],
      ["zh-TW", "繁體中文"],
      ["en", "English"],
    ],
    language,
  );
  locale.onchange = () => {
    if (store(languageKey, locale.value)) location.reload();
    else locale.value = language;
  };
  prefersDark.addEventListener("change", applyTheme);
  applyTheme();
}
