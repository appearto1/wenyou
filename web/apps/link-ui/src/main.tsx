import React from "react";
import ReactDOM from "react-dom/client";
import { I18nProvider } from "@mtsec/i18n";
import "./index.css";
import { LinkUIApp } from "./App";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <I18nProvider>
      <LinkUIApp />
    </I18nProvider>
  </React.StrictMode>
);
