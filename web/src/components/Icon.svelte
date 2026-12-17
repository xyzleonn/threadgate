<script lang="ts" module>
  // Own 20x20 line icons, so no icon library or font is needed.
  const paths = {
    overview: 'M3 4v12M17 4v12M3 10h5M12 10h5M8 6l2 4-2 4M12 6l-2 4 2 4',
    devices: 'M3 5h10v8H3zM1.500 16h13M15 8h3v9h-3z',
    phone: 'M6 2.500h8v15H6zM9 15h2',
    tablet: 'M4 2.500h12v15H4zM9 15h2',
    laptop: 'M4 4.500h12v9H4zM2 16h16',
    desktop: 'M2.500 3.500h15v10h-15zM10 13.500v3M6.500 16.500h7',
    other: 'M10 3a7 7 0 100 14 7 7 0 000-14zM10 9.900v.2',
    plus: 'M10 4v12M4 10h12',
    more: 'M4.500 10h.1M10 10h.1M15.500 10h.1',
    warning: 'M10 3l8 14H2zM10 8v4M10 14.500v.1',
    check: 'M4 10.500l4 4 8-9',
    down: 'M10 4v11M5.500 11l4.500 4.500 4.500-4.500',
    up: 'M10 16V5M5.500 9L10 4.500 14.500 9',
    lock: 'M5 9h10v8H5zM7 9V6.500a3 3 0 016 0V9',
    settings: 'M3 6h8M15 6h2M13 4v4M3 14h2M9 14h8M7 12v4',
    shield:
      'M10 2.500l6.500 2.500v4.500c0 4.200-2.700 6.800-6.500 8-3.800-1.200-6.500-3.800-6.500-8V5z',
    search: 'M9 3.500a5.500 5.500 0 100 11 5.500 5.500 0 000-11zM13 13l4 4',
  };
  export type IconName = keyof typeof paths;
</script>

<script lang="ts">
  let { name, size = 20 }: { name: IconName; size?: number } = $props();
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 20 20"
  fill="none"
  stroke="currentColor"
  stroke-width={name === 'more' ? 2.4 : 1.5}
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  <path d={paths[name]} />
</svg>

<style>
  svg {
    flex: none;
  }
</style>
