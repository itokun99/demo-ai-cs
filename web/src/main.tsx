import { Cpu, HardDrive, Headphones, MemoryStick, Monitor } from "lucide-react";
import { createRoot } from "react-dom/client";
import { ChatWidget } from "./ChatWidget";
import "./style.css";

function Storefront() {
  return (
    <>
      <header className="site-header shell">
        <span className="wordmark"><Cpu size={22} aria-hidden="true" /> ByteKomputer</span>
        <span className="site-label">Demo layanan pelanggan</span>
      </header>
      <main className="shell">
        <section className="hero" aria-labelledby="store-heading">
          <div className="intro">
            <h1 id="store-heading">Tanya sebelum<br />rakit.</h1>
            <p>Cek harga, stok, dan kecocokan komponen lewat chat. Kalau pertanyaanmu butuh bantuan lebih lanjut, kamu bisa lanjut langsung ke tim CS.</p>
          </div>
          <aside className="catalog" aria-labelledby="catalog-heading">
            <h2 id="catalog-heading">Contoh katalog</h2>
            <ul>
              <li><HardDrive aria-hidden="true" /><span>Kingston NV3 1 TB<small>SSD NVMe</small></span></li>
              <li><MemoryStick aria-hidden="true" /><span>Kingston Fury Beast 16 GB<small>RAM DDR4</small></span></li>
              <li><Monitor aria-hidden="true" /><span>Rakit PC sesuai kebutuhan<small>Jasa perakitan</small></span></li>
            </ul>
          </aside>
        </section>
        <footer className="site-footer"><Headphones size={18} aria-hidden="true" /> Katalog dan kebijakan toko hanya untuk simulasi.</footer>
      </main>
      <ChatWidget />
    </>
  );
}

const root = document.getElementById("root");
if (!root) throw new ReferenceError("Missing application root");
createRoot(root).render(<Storefront />);
