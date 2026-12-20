/* Diagram viewer: renders figure.diagram-viewer elements produced by
   layouts/_markup/render-codeblock-mermaid.html with Mermaid + svg-pan-zoom. */
(function () {
    "use strict";

    var COLOR_ATTR = "data-color"; // E25DX: <html data-color="light|dark">
    var HEIGHT_PATTERN = /^\d+(\.\d+)?(px|vh|rem|em)$/;
    var ZOOM_STEP = 1.25;
    var PAN_STEP = 40;
    var rendered = [];

    function isDark() {
        return document.documentElement.getAttribute(COLOR_ATTR) === "dark";
    }

    function initMermaid() {
        window.mermaid.initialize({
            startOnLoad: false,
            securityLevel: "antiscript",
            logLevel: "error",
            suppressErrorRendering: true,
            layout: "elk",
            theme: isDark() ? "dark" : "default",
        });
    }

    function makeButton(label, glyph, onClick) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "diagram-viewer__btn";
        btn.setAttribute("aria-label", label);
        btn.title = label;
        btn.textContent = glyph;
        btn.addEventListener("click", onClick);
        return btn;
    }

    function showError(viewer, err) {
        viewer.stage.textContent = "";
        var box = document.createElement("div");
        box.className = "diagram-viewer__error";
        box.setAttribute("role", "alert");
        box.textContent = "Unable to render diagram: " + (err && err.message ? err.message : String(err));
        viewer.stage.appendChild(box);
    }

    function destroyZoom(viewer) {
        if (viewer.zoom) {
            viewer.zoom.destroy();
            viewer.zoom = null;
        }
    }

    function isMeasurable(stage) {
        return stage.clientWidth > 0 && stage.clientHeight > 0;
    }

    function attachZoom(viewer, svg) {
        if (!isMeasurable(viewer.stage)) {
            // Hidden (e.g. closed <details>): svg-pan-zoom would measure zero.
            viewer.pendingSvg = svg;
            return;
        }
        viewer.pendingSvg = null;
        svg.removeAttribute("width");
        svg.removeAttribute("height");
        svg.style.maxWidth = "none";
        svg.style.width = "100%";
        svg.style.height = "100%";
        viewer.zoom = window.svgPanZoom(svg, {
            zoomEnabled: true,
            panEnabled: true,
            controlIconsEnabled: false,
            mouseWheelZoomEnabled: false,
            dblClickZoomEnabled: false,
            fit: true,
            center: true,
            minZoom: 0.2,
            maxZoom: 20,
        });
    }

    async function render(viewer) {
        var token = ++viewer.token;
        try {
            var result = await window.mermaid.render(viewer.id + "-svg-" + token, viewer.source);
            if (token !== viewer.token) {
                return;
            }
            destroyZoom(viewer);
            viewer.pendingSvg = null;
            viewer.stage.innerHTML = result.svg;
            attachZoom(viewer, viewer.stage.querySelector("svg"));
        } catch (err) {
            if (token === viewer.token) {
                destroyZoom(viewer);
                viewer.pendingSvg = null;
                showError(viewer, err);
            }
        }
    }

    // Initializes a deferred zoom once visible; refits when a hidden one reappears.
    function onVisibilityChange(viewer) {
        var measurable = isMeasurable(viewer.stage);
        if (measurable && viewer.pendingSvg && viewer.pendingSvg.isConnected) {
            attachZoom(viewer, viewer.pendingSvg);
        } else if (measurable && !viewer.wasMeasurable) {
            refit(viewer);
        }
        viewer.wasMeasurable = measurable;
    }

    function watchVisibility(viewer) {
        var check = function () { onVisibilityChange(viewer); };
        if (window.ResizeObserver) {
            new ResizeObserver(check).observe(viewer.stage);
        }
        var details = viewer.figure.closest("details");
        while (details) {
            details.addEventListener("toggle", check);
            details = details.parentElement && details.parentElement.closest("details");
        }
    }

    function refit(viewer) {
        if (!viewer.zoom) {
            return;
        }
        viewer.zoom.resize();
        viewer.zoom.fit();
        viewer.zoom.center();
    }

    function toggleFullscreen(viewer) {
        if (document.fullscreenElement === viewer.figure) {
            return document.exitFullscreen();
        }
        if (viewer.figure.requestFullscreen) {
            return viewer.figure.requestFullscreen();
        }
    }

    function onKeydown(viewer, event) {
        if (!viewer.zoom || event.altKey || event.ctrlKey || event.metaKey) {
            return;
        }
        var handlers = {
            "+": function () { viewer.zoom.zoomBy(ZOOM_STEP); },
            "=": function () { viewer.zoom.zoomBy(ZOOM_STEP); },
            "-": function () { viewer.zoom.zoomBy(1 / ZOOM_STEP); },
            "0": function () { refit(viewer); },
            ArrowLeft: function () { viewer.zoom.panBy({ x: PAN_STEP, y: 0 }); },
            ArrowRight: function () { viewer.zoom.panBy({ x: -PAN_STEP, y: 0 }); },
            ArrowUp: function () { viewer.zoom.panBy({ x: 0, y: PAN_STEP }); },
            ArrowDown: function () { viewer.zoom.panBy({ x: 0, y: -PAN_STEP }); },
        };
        var handler = handlers[event.key];
        if (handler) {
            event.preventDefault();
            handler();
        }
    }

    function buildToolbar(viewer) {
        var bar = document.createElement("div");
        bar.className = "diagram-viewer__toolbar";
        bar.setAttribute("role", "toolbar");
        bar.setAttribute("aria-label", viewer.title + " controls");
        bar.appendChild(makeButton("Zoom in", "+", function () { viewer.zoom && viewer.zoom.zoomBy(ZOOM_STEP); }));
        bar.appendChild(makeButton("Zoom out", "\u2212", function () { viewer.zoom && viewer.zoom.zoomBy(1 / ZOOM_STEP); }));
        bar.appendChild(makeButton("Reset zoom", "\u21BA", function () { refit(viewer); }));
        bar.appendChild(makeButton("Toggle fullscreen", "\u26F6", function () { toggleFullscreen(viewer); }));
        return bar;
    }

    function buildStage(viewer) {
        var stage = document.createElement("div");
        stage.className = "diagram-viewer__stage";
        stage.tabIndex = 0;
        stage.setAttribute("role", "group");
        stage.setAttribute("aria-label", viewer.title + ". Use plus, minus, zero and arrow keys to zoom and pan.");
        stage.addEventListener("keydown", function (e) { onKeydown(viewer, e); });
        return stage;
    }

    function setup(figure) {
        var height = figure.dataset.diagramHeight;
        var viewer = {
            figure: figure,
            id: figure.dataset.diagramId,
            title: figure.dataset.diagramTitle,
            source: figure.dataset.mermaid,
            zoom: null,
            pendingSvg: null,
            wasMeasurable: false,
            token: 0,
        };
        if (HEIGHT_PATTERN.test(height)) {
            figure.style.setProperty("--diagram-height", height);
        }
        figure.textContent = "";
        viewer.stage = buildStage(viewer);
        figure.appendChild(buildToolbar(viewer));
        figure.appendChild(viewer.stage);
        rendered.push(viewer);
        watchVisibility(viewer);
        return render(viewer);
    }

    function watchTheme() {
        new MutationObserver(function () {
            initMermaid();
            rendered.forEach(render);
        }).observe(document.documentElement, { attributes: true, attributeFilter: [COLOR_ATTR] });
    }

    function watchFullscreen() {
        document.addEventListener("fullscreenchange", function () {
            rendered.forEach(refit);
        });
    }

    function init() {
        var figures = document.querySelectorAll("figure.diagram-viewer");
        if (!figures.length) {
            return;
        }
        initMermaid();
        watchTheme();
        watchFullscreen();
        figures.forEach(setup);
    }

    if (document.readyState === "loading") {
        document.addEventListener("DOMContentLoaded", init);
    } else {
        init();
    }
})();
