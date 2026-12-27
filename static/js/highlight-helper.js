// static/js/hljs-init.js
import hljs from 'highlight.js/lib/core';
import go from 'highlight.js/lib/languages/go';
import php from 'highlight.js/lib/languages/php';
import json from 'highlight.js/lib/languages/json';

hljs.registerLanguage('go', go);
hljs.registerLanguage('php', php);
hljs.registerLanguage('json', json);

// Make it available to plain scripts / inline HTML
window.hljs = hljs;

function runHighlight() {
  hljs.highlightAll();
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', runHighlight);
} else {
  runHighlight();
}