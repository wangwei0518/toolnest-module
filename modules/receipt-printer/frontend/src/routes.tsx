import type { ToolNestModuleRoute } from "@toolnest/react-module-sdk";

import { ModuleApp } from "./app";

export const routes: ToolNestModuleRoute[] = [
  { key: "receipt-printer:overview", path: "", render: () => <ModuleApp /> },
];
