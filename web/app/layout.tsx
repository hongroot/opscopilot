import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "OPS AGENT 4.0 | Control Plane",
  description: "Enterprise hybrid-cloud intelligent operations control plane",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="zh-CN">
      <body>{children}</body>
    </html>
  );
}
