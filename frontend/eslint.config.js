import js from "@eslint/js";
import reactHooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist/", "wailsjs/", "node_modules/"] },
  js.configs.recommended,
  ...tseslint.configs.strict,
  // noUncheckedIndexedAccess is on, so "!" marks the places where an entry is known to exist.
  { rules: { "@typescript-eslint/no-non-null-assertion": "off" } },
  {
    files: ["src/**/*.{ts,tsx}"],
    plugins: { "react-hooks": reactHooks },
    rules: {
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "error",
      // Configurations are untrusted: never turn their text into markup or code.
      "no-restricted-syntax": [
        "error",
        { selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']", message: "Render text." },
      ],
      "no-restricted-properties": ["error", { property: "innerHTML", message: "Render text." }],
      "no-eval": "error",
      "no-implied-eval": "error",
      "no-new-func": "error",
    },
  },
);
