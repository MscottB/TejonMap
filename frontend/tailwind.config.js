/** @type {import('tailwindcss').Config} */
export default {
  content: [
    './index.html',
    './src/**/*.{vue,js,ts,jsx,tsx}',
  ],
  theme: {
    extend: {
      colors: {
        'tejon-navy': '#1E2B3C',
        'tejon-emerald': '#0FA968',
        'tejon-emerald-dark': '#097D4C',
      },
    },
  },
  plugins: [],
}
