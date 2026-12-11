import type { ToolNestModuleContext, ToolNestModuleRoute } from "@toolnest/react-module-sdk";

import { ModuleApp } from "./app";

export function createRoutes(context: ToolNestModuleContext): ToolNestModuleRoute[] {
  return [{
    key: "receipt-printer:overview",
    path: "",
    render: () => <ModuleApp apiClient={context.apiClient} notify={context.notify} />,
  }];
}
