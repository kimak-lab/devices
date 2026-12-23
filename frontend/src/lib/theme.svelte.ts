// The color theme. It is kept in localStorage, not in the settings file, so that
// the script in index.html can apply it before the first paint.
export type Theme = 'system' | 'light' | 'dark';

const systemDark = matchMedia('(prefers-color-scheme: dark)');

export const theme = $state({ choice: load() });

function load(): Theme {
  try {
    const t = localStorage.getItem('theme');
    if (t === 'light' || t === 'dark') return t;
  } catch {}
  return 'system';
}

// Keep in sync with the script in index.html.
function apply() {
  const dark = theme.choice === 'dark' || (theme.choice === 'system' && systemDark.matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
}

export function setTheme(choice: Theme) {
  theme.choice = choice;
  try {
    localStorage.setItem('theme', choice);
  } catch {}
  apply();
}

systemDark.addEventListener('change', apply);
apply();
