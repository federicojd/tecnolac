(() => {
  const form = document.querySelector('form[data-inline-editor]');
  if (!form) return;
  const status = document.getElementById('edit-status');
  const fields = form.querySelectorAll('.visual-document textarea');
  const revision = form.elements.namedItem('revision');
  const button = form.querySelector('button[type="submit"]');
  const snapshot = () => {
    const data = new URLSearchParams(new FormData(form));
    data.delete('revision');
    return data.toString();
  };
  let saved = snapshot(), dirty = false, saving = false, composing = false;
  let timer, blocked = false;
  const show = (text, error = false) => {
    status.textContent = text;
    status.classList.toggle('unsaved', error);
  };
  const resize = field => {
    field.style.height = 'auto';
    field.style.height = `${field.scrollHeight + 2}px`;
  };
  const update = () => {
    clearTimeout(timer);
    dirty = snapshot() !== saved;
    if (!saving && !blocked) show(dirty ? 'Cambios pendientes…' : 'Guardado', dirty);
    if (dirty && !blocked && !composing) timer = setTimeout(save, 900);
  };
  async function save() {
    clearTimeout(timer);
    if (saving || composing) return;
    dirty = snapshot() !== saved;
    if (!dirty) { show('Guardado'); return; }
    if (blocked) return;
    const sent = snapshot();
    const data = new URLSearchParams(new FormData(form));
    saving = true;
    show('Guardando…');
    button.textContent = 'Guardando…';
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 15000);
    try {
      const response = await fetch(form.action, {
        method: 'POST', body: data, headers: { Accept: 'application/json' },
        signal: controller.signal
      });
      if (!response.ok) {
        const detail = (await response.text()).trim();
        if (response.status === 409 || response.status === 403 || response.status === 400) blocked = true;
        throw new Error(detail || 'No se pudo guardar');
      }
      const result = await response.json();
      if (!result.revision) throw new Error('Respuesta de guardado inválida');
      revision.value = result.revision;
      saved = sent;
      dirty = snapshot() !== saved;
      show(dirty ? 'Cambios pendientes…' : 'Guardado', dirty);
    } catch (error) {
      dirty = true;
      show(`Sin guardar: ${error.message}. El texto sigue en esta página.`, true);
      // Si no se recibió confirmación, no repetir silenciosamente una escritura.
    } finally {
      clearTimeout(timeout);
      saving = false;
      button.textContent = blocked ? 'No se pudo guardar' : 'Guardar ahora';
    }
    if (dirty && !blocked && saved === sent) timer = setTimeout(save, 900);
  }
  fields.forEach(field => {
    resize(field);
    field.addEventListener('input', () => { resize(field); update(); });
    field.addEventListener('compositionstart', () => { composing = true; clearTimeout(timer); });
    field.addEventListener('compositionend', () => { composing = false; update(); });
  });
  form.addEventListener('change', update);
  window.addEventListener('resize', () => fields.forEach(resize));
  window.addEventListener('beforeunload', event => {
    if (dirty || saving) { event.preventDefault(); event.returnValue = ''; }
  });
  form.addEventListener('submit', event => { event.preventDefault(); save(); });
  document.addEventListener('keydown', event => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
      event.preventDefault(); save();
    }
  });
  show('Guardado');
  button.textContent = 'Guardar ahora';
})();
