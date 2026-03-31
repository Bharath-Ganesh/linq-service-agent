import type { Metadata } from 'next';
import { Geist } from 'next/font/google';
import './globals.css';

const geist = Geist({ subsets: ['latin'] });

export const metadata: Metadata = {
  title: 'FitLoop',
  description: 'FitLoop Concierge+ — premium fitness & lifestyle',
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className={`${geist.className} text-gray-100 antialiased min-h-screen relative`}>
        <div
          className="pointer-events-none fixed inset-0 -z-20 bg-cover bg-center bg-no-repeat bg-[url('/fitloop-bg.svg')]"
          aria-hidden
        />
        <div className="pointer-events-none fixed inset-0 -z-10 bg-gray-950/82 backdrop-blur-[2px]" aria-hidden />
        {children}
      </body>
    </html>
  );
}
