import { defineConfig, minimal2023Preset } from "@vite-pwa/assets-generator/config";

const brand = "#0f766e";

export default defineConfig({
  headLinkOptions: {
    preset: "2023",
  },
  preset: {
    ...minimal2023Preset,
    maskable: {
      ...minimal2023Preset.maskable,
      resizeOptions: { background: brand, fit: "contain" },
    },
    apple: {
      ...minimal2023Preset.apple,
      resizeOptions: { background: brand, fit: "contain" },
    },
  },
  images: ["public/icon.svg"],
});
