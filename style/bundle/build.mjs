import { mkdirSync } from "node:fs";
import esbuild from "esbuild";
import packageJson from "./package.json" with { type: "json" };

const version = packageJson.dependencies.mermaid.replace(/^[^\d]*/, "");
const out = `../mermaid-bundle-${version}.js`;
esbuild.buildSync({
  entryPoints: ["entry.js"],
  bundle: true,
  format: "iife",
  platform: "browser",
  target: ["es2019"],
  outfile: out,
  sourcemap: false,
  minify: true,
  legalComments: "inline",
});
console.log("wrote", out);
