<script lang="ts" module>
  // 24×24 outline icons, drawn with a 2px round stroke. Decorative only:
  // the button around an icon carries the accessible name.
  const PATHS = {
    snooze: 'M12 21a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM12 9v4l2.5 2.5M5 3 2 6M19 3l3 3',
    skip: 'M5 5l10 7-10 7zM19 5v14',
    pause: 'M8 5v14M16 5v14',
    resume: 'M7 5l12 7-12 7z',
    edit: 'M4 20h4L19 9l-4-4L4 16zM13.5 6.5l4 4',
    bell: 'M6 16v-5a6 6 0 0 1 12 0v5l2 2H4zM10 21h4',
    bellOff: 'M6 16v-5a6 6 0 0 1 12 0v5l2 2H4zM10 21h4M3 3l18 18',
    archive: 'M3 4h18v5H3zM5 9v11h14V9M10 13h4',
    trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6',
    user: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21a8 8 0 0 1 16 0',
    users: 'M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21a7 7 0 0 1 14 0M16 3.5a4 4 0 0 1 0 7M18 14a6 6 0 0 1 4 7',
    lock: 'M5 11h14v10H5zM8 11V7a4 4 0 0 1 8 0v4',
    shield: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z',
    plug: 'M9 2v6M15 2v6M6 8h12v4a6 6 0 0 1-12 0zM12 18v4',
    download: 'M12 3v12M7 10l5 5 5-5M4 21h16',
    sliders: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
    link: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1',
    clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 3',
    gauge: 'M4 18a8 8 0 1 1 16 0M12 18l4-6',
    refresh: 'M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5',
    mail: 'M4 6h16v12H4zM4 7l8 6 8-6',
    repeat: 'M17 2l4 4-4 4M3 11V9a3 3 0 0 1 3-3h15M7 22l-4-4 4-4M21 13v2a3 3 0 0 1-3 3H3',
    note: 'M14 3H6v18h12V7zM14 3v4h4M8 12h8M8 16h5',
    tag: 'M3 12V4h8l10 10-8 8zM7.5 8.5h.01',
    chevron: 'M9 6l6 6-6 6',
    home: 'M3 11l9-7 9 7M5 10v10h14V10',
    calendar: 'M4 6h16v14H4zM4 10h16M8 3v4M16 3v4',
    plus: 'M12 5v14M5 12h14',
    check: 'M5 12.5l4.5 4.5L19 7',
    settings: 'M10.21 4.82L10.5 2.52L13.5 2.52L13.79 4.82A7.4 7.4 0 0 1 15.81 5.66L17.64 4.23L19.77 6.36L18.34 8.19A7.4 7.4 0 0 1 19.18 10.21L21.48 10.5L21.48 13.5L19.18 13.79A7.4 7.4 0 0 1 18.34 15.81L19.77 17.64L17.64 19.77L15.81 18.34A7.4 7.4 0 0 1 13.79 19.18L13.5 21.48L10.5 21.48L10.21 19.18A7.4 7.4 0 0 1 8.19 18.34L6.36 19.77L4.23 17.64L5.66 15.81A7.4 7.4 0 0 1 4.82 13.79L2.52 13.5L2.52 10.5L4.82 10.21A7.4 7.4 0 0 1 5.66 8.19L4.23 6.36L6.36 4.23L8.19 5.66A7.4 7.4 0 0 1 10.21 4.82zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z',
    chevronDown: 'M6 9l6 6 6-6',
    shieldAlert: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6zM12 8.5v4M12 16h.01',
    shieldCheck: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6zM8.5 12l2.5 2.5 4.5-5',
    sparkle: 'M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9zM19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z',
  } as const;
  export type IconName = keyof typeof PATHS;
</script>

<script lang="ts">
  let { name, size = 20 }: { name: IconName; size?: number } = $props();
</script>

<svg aria-hidden="true" viewBox="0 0 24 24" width={size} height={size}><path d={PATHS[name]} fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
