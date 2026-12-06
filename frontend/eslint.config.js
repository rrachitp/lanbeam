import js from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist", "wailsjs", "node_modules"] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    languageOptions: { globals: globals.browser },
    rules: {
      "no-restricted-properties": ["error",
        { property: "innerHTML", message: "Build DOM with h() so peer text is never parsed as HTML." },
        { property: "outerHTML", message: "Build DOM with h()." }],
      "no-restricted-syntax": ["error", { selector: "CallExpression[callee.property.name='insertAdjacentHTML']", message: "Build DOM with h()." }],
      "@typescript-eslint/no-non-null-assertion": "off",
    },
  },
);
