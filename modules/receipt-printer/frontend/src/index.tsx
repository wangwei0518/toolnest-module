import type { ToolNestReactFrontendModule } from "@toolnest/react-module-sdk";

import { menu } from "./menu";
import { permissions } from "./permissions";
import { createRoutes } from "./routes";
import "./styles.css";

const module: ToolNestReactFrontendModule = {
  id: "receipt-printer",
  version: "0.1.2",
  layout: { content: "padded" },
  install(context) {
    context.registerRoutes(createRoutes(context));
    context.registerMenus([menu]);
    context.registerPermissions(permissions);
  },
};

export default module;
