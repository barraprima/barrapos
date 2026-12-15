// Minimal standalone renderer for the *.dc.html mockups.
// Lets each screen open directly in a browser outside the design canvas.
// Supports: <helmet>, {{expr}} holes in text and attributes, <sc-for list as>, <sc-if value>,
// and a `class Component extends DCLogic { renderVals() }` script.
(function () {
  class DCLogic {}
  window.DCLogic = DCLogic;

  function evaluate(expr, scope) {
    const keys = Object.keys(scope);
    try {
      return new Function(...keys, 'return (' + expr + ');')(...keys.map((k) => scope[k]));
    } catch (e) {
      console.warn('dc: cannot evaluate', expr, e);
      return undefined;
    }
  }

  const HOLE = /\{\{([\s\S]+?)\}\}/g;
  const single = (s) => { const m = s.trim().match(/^\{\{([\s\S]+?)\}\}$/); return m ? m[1] : null; };

  function fill(str, scope) {
    return str.replace(HOLE, (_, e) => { const v = evaluate(e, scope); return v == null ? '' : String(v); });
  }

  function render(node, scope) {
    for (const child of Array.from(node.childNodes)) {
      if (child.nodeType === Node.TEXT_NODE) {
        if (child.nodeValue.includes('{{')) child.nodeValue = fill(child.nodeValue, scope);
        continue;
      }
      if (child.nodeType !== Node.ELEMENT_NODE) continue;
      const tag = child.tagName.toLowerCase();

      if (tag === 'sc-for') {
        const list = evaluate(single(child.getAttribute('list')) || '[]', scope) || [];
        const as = child.getAttribute('as') || 'item';
        const frag = document.createDocumentFragment();
        list.forEach((item, index) => {
          const box = document.createElement('div');
          box.innerHTML = child.innerHTML;
          render(box, { ...scope, [as]: item, index });
          while (box.firstChild) frag.appendChild(box.firstChild);
        });
        child.replaceWith(frag);
        continue;
      }

      if (tag === 'sc-if') {
        const ok = evaluate(single(child.getAttribute('value')) || 'false', scope);
        if (ok) {
          render(child, scope);
          child.replaceWith(...Array.from(child.childNodes));
        } else {
          child.remove();
        }
        continue;
      }

      for (const attr of Array.from(child.attributes)) {
        if (!attr.value.includes('{{')) continue;
        if (attr.name.startsWith('hint-')) { child.removeAttribute(attr.name); continue; }
        const only = single(attr.value);
        if (only !== null) {
          const v = evaluate(only, scope);
          if (v === false || v == null) { child.removeAttribute(attr.name); continue; }
          if (v === true) { child.setAttribute(attr.name, ''); continue; }
          child.setAttribute(attr.name, String(v));
        } else {
          child.setAttribute(attr.name, fill(attr.value, scope));
        }
      }
      render(child, scope);
    }
  }

  function boot() {
    const root = document.querySelector('x-dc');
    if (!root) return;

    const helmet = root.querySelector('helmet');
    if (helmet) {
      for (const el of Array.from(helmet.children)) document.head.appendChild(el);
      helmet.remove();
    }

    let vals = {};
    const script = document.querySelector('script[data-dc-script]');
    if (script) {
      try {
        const Component = new Function('DCLogic', script.textContent + '\nreturn Component;')(DCLogic);
        vals = new Component().renderVals() || {};
      } catch (e) {
        console.warn('dc: component script failed', e);
      }
    }

    render(root, vals);
    root.style.display = 'block';
  }

  const style = document.createElement('style');
  style.textContent = 'x-dc{display:none}';
  document.head.appendChild(style);

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
  else boot();
})();
