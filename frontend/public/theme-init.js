// Pick the theme before the first paint so the page doesn't flash.
// Same rule as src/lib/theme.ts: light 06:00-18:00 local time, dark
// otherwise, unless a manual switch is still in effect. It's a separate file
// because the content security policy blocks inline scripts.
(function () {
  var dark;
  try {
    var override = JSON.parse(localStorage.getItem("jobira-theme-override") || "null");
    if (override && override.until > Date.now()) dark = override.theme === "dark";
  } catch (e) {}
  if (dark === undefined) {
    var hour = new Date().getHours();
    dark = hour < 6 || hour >= 18;
  }
  document.documentElement.classList.toggle("dark", dark);
  document.documentElement.style.colorScheme = dark ? "dark" : "light";
})();
