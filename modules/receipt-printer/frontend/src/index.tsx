import type { ToolNestReactFrontendModule } from "@toolnest/react-module-sdk";

import { menu } from "./menu";
import { permissions } from "./permissions";
import { routes } from "./routes";
import "./styles.css";

const module: ToolNestReactFrontendModule = {
  id: "receipt-printer",
  version: "0.1.0",
  layout: { content: "padded" },
  install(context) {
    context.registerRoutes(routes);
    context.registerMenus([menu]);
    context.registerPermissions(permissions);
  },
};

export default module;
