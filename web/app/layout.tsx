import type { Metadata } from "next";
import localFont from "next/font/local";
import type { ReactNode } from "react";
import "./globals.css";

const interfaceFont = localFont({
  src: "./fonts/switzer-variable.woff2",
  variable: "--font-interface",
  weight: "100 900",
  style: "normal",
  display: "swap",
});

const editorialFont = localFont({
  src: [
    { path: "./fonts/newsreader-latin.woff2", weight: "200 800", style: "normal" },
    { path: "./fonts/newsreader-italic-latin.woff2", weight: "400", style: "italic" },
  ],
  variable: "--font-editorial",
  display: "swap",
});

export const metadata: Metadata = {
  title: "MyCasaPro",
  description: "Private home record and contractor work desk for repairs, systems, manuals, visits, and payments.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" data-scroll-behavior="smooth">
      <body className={`${interfaceFont.variable} ${editorialFont.variable}`}>{children}</body>
    </html>
  );
}
