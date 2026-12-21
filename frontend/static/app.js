(() => {
  function applyTheme() {
    root.dataset.theme = theme || (system.matches ? "dark" : "light");
  }

  const root = document.documentElement;
  const system = matchMedia("(prefers-color-scheme: dark)");
  let theme;
  try { theme = localStorage.getItem("tau-theme"); } catch { }
  system.addEventListener("change", applyTheme);
  document.addEventListener("click", event => {
    if (!event.target.closest(".theme-toggle")) return;
    theme = root.dataset.theme === "dark" ? "light" : "dark";
    applyTheme();
    try { localStorage.setItem("tau-theme", theme); } catch { }
  });


  function renderFormulas() {
    if (!window.renderMathInElement) return;
    for (const source of document.querySelectorAll(".latex-source")) {
      window.renderMathInElement(source, {
        delimiters: [
          { left: "$$", right: "$$", display: true },
          { left: "$", right: "$", display: false }
        ],
        ignoredClasses: ["katex", "katex-error"],
        throwOnError: false
      });
    }
  }

  const diagramSources = new WeakSet();
  let mermaidModule;
  let diagramID = 0;
  async function renderDiagrams() {
    for (const source of document.querySelectorAll(".lecture pre > code.language-mermaid")) {
      if (diagramSources.has(source)) continue;
      diagramSources.add(source);
      try {
        mermaidModule ??= import("https://cdn.jsdelivr.net/npm/mermaid@11.16.0/dist/mermaid.esm.min.mjs")
          .then(({ default: mermaid }) => {
            mermaid.initialize({ startOnLoad: false, securityLevel: "strict", suppressErrorRendering: true });
            return mermaid;
          });
        const mermaid = await mermaidModule;
        await document.fonts.ready;
        if (!source.isConnected) continue;
        const { svg } = await mermaid.render(`lecture-diagram-${++diagramID}`, source.textContent);
        const diagram = document.createElement("figure");
        diagram.className = "lecture-diagram";
        diagram.innerHTML = svg;
        source.parentElement.replaceWith(diagram);
      } catch (error) {
        console.warn("Не удалось отрисовать диаграмму Mermaid.", error);
      }
    }
  }
  function init() {
    applyTheme();
    renderFormulas();
    renderDiagrams();
  }
  init();
  document.body.addEventListener("htmx:afterSwap", init);
  document.body.addEventListener("htmx:historyRestore", init);
  window.addEventListener("pageshow", event => { if (event.persisted) init(); });
})();
