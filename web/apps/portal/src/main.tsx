import React from "react";
import ReactDOM from "react-dom/client";
import { I18nProvider } from "@mtsec/i18n";
import "./index.css";
import { PortalApp } from "./App";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <I18nProvider>
      <PortalApp />
    </I18nProvider>
  </React.StrictMode>
);
