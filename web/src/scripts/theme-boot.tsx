/**
 * Boot script that reads user preference values (theme mode, theme preset,
 * content layout, navbar style) from localStorage (mirrored) or cookies before
 * hydration, so the first paint matches persisted preferences without flicker.
 * Runs early in <head>; RootLayout stays static.
 */
import { PREFERENCE_DEFAULTS, PREFERENCE_PERSISTENCE, PREFERENCE_VALUES } from "@/lib/preferences/preferences-config";

export function ThemeBootScript() {
  const code = `
    (function () {
      var root = document.documentElement;
      var persistence = ${JSON.stringify(PREFERENCE_PERSISTENCE)};
      var defaults = ${JSON.stringify(PREFERENCE_DEFAULTS)};
      var allowed = ${JSON.stringify(PREFERENCE_VALUES)};
      var cookies;

      function readPreference(key) {
        if (persistence[key] === "none") return defaults[key];
        try {
          var local = window.localStorage.getItem(key);
          if (allowed[key].includes(local)) return local;
        } catch (e) { /* Storage can be unavailable independently of cookies. */ }
        if (persistence[key] === "localStorage") return defaults[key];
        try {
          if (!cookies) cookies = document.cookie.split(";");
          var prefix = key + "=";
          var row = cookies.find(function (c) { return c.trim().startsWith(prefix); });
          if (row) {
            var value = decodeURIComponent(row.trim().slice(prefix.length));
            if (allowed[key].includes(value)) return value;
          }
        } catch (e) { /* Ignore inaccessible or malformed cookies. */ }
        return defaults[key];
      }

      Object.keys(defaults).forEach(function (key) {
        root.setAttribute("data-" + key.replace(/_/g, "-"), readPreference(key));
      });
      var mode = root.getAttribute("data-theme-mode");
      var dark = mode === "dark" || (mode === "system" && window.matchMedia &&
        window.matchMedia("(prefers-color-scheme: dark)").matches);
      var resolved = dark ? "dark" : "light";
      root.classList.toggle("dark", !!dark);
      root.setAttribute("data-resolved-theme", resolved);
      root.style.colorScheme = resolved;
    })();
  `;

  /* biome-ignore lint/security/noDangerouslySetInnerHtml: required for pre-hydration boot script */
  return <script dangerouslySetInnerHTML={{ __html: code }} />;
}
