import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { Uygulama } from "./App";
import { wailsArka } from "./arka";
import "./uygulama.css";

const gorunum = new URLSearchParams(location.search).get("gorunum") === "pencere" ? "pencere" : "panel";
createRoot(document.getElementById("kok")!).render(
  <StrictMode>
    <Uygulama arka={wailsArka()} gorunum={gorunum} />
  </StrictMode>,
);
