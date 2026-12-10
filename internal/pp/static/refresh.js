// Only read views include this enhancement. Never reload or replace a form.
(() => {
  const script = document.currentScript;
  const base = script.dataset.generation;
  const check = async () => {
    if (!document.hidden) {
      try {
        const response = await fetch('/changes', {cache: 'no-store'});
        if (response.ok && (await response.text()) !== base) {
          const notice = document.createElement('p');
          notice.setAttribute('role', 'status');
          const link = document.createElement('a');
          link.href = location.href;
          link.textContent = 'Refresh this view';
          notice.append('Project notes have changed. ', link);
          document.querySelector('main').prepend(notice);
          return;
        }
      } catch { /* Offline: the current view and inputs remain untouched. */ }
    }
    setTimeout(check, 5000);
  };
  setTimeout(check, 5000);
})();
