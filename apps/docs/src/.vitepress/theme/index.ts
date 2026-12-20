import DefaultTheme from "vitepress/theme";
import type { Theme } from "vitepress";
import OpsDockHome from "./components/OpsDockHome.vue";
import "./custom.css";

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component("OpsDockHome", OpsDockHome);
  },
} satisfies Theme;
