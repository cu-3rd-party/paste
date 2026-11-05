import {showErrorToast} from './toast.ts';

const copiedMs = 1500;

async function textFor(button: HTMLButtonElement): Promise<string | null> {
  // data-copy-url: the contents of a paste, fetched raw so line numbers stay out
  if (button.dataset.copyUrl) {
    const response = await fetch(button.dataset.copyUrl);
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    return response.text();
  }
  return document.getElementById(button.dataset.copy!)?.textContent ?? null;
}

// Listens on document: the buttons come and go with htmx swaps.
document.addEventListener('click', async (event) => {
  const button = (event.target as Element).closest<HTMLButtonElement>('[data-copy], [data-copy-url]');
  if (!button) return;
  try {
    const text = await textFor(button);
    if (text === null) return;
    await navigator.clipboard.writeText(text);
  } catch {
    showErrorToast('Не удалось скопировать');
    return;
  }
  const label = button.dataset.label ?? button.textContent;
  button.dataset.label = label;
  button.textContent = 'Скопировано';
  setTimeout(() => {
    button.textContent = label;
  }, copiedMs);
});
