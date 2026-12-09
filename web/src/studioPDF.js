// Local extraction: only an explicit OCR run uploads rendered page images.
export async function readPDF(file, pageLimit, render = false) {
  if (!file || file.size > 20 * 1024 * 1024) throw new Error('PDF must be under 20 MB');
  const pdfjs = await import('pdfjs-dist');
  const worker = await import('pdfjs-dist/build/pdf.worker.min.mjs?url');
  pdfjs.GlobalWorkerOptions.workerSrc = worker.default;
  const task = pdfjs.getDocument({ data: await file.arrayBuffer(), isEvalSupported: false, enableXfa: false, disableAutoFetch: true });
  let doc;
  try {
    doc = await task.promise;
    const pages = [];
    const count = Math.min(doc.numPages, Math.max(1, Math.min(5, Number(pageLimit) || 1)));
    for (let i=1; i<=count; i++) {
      const page = await doc.getPage(i);
      const items = await page.getTextContent();
      const result = { number: i, text: items.items.map(x => (x.str || '') + (x.hasEOL ? '\n' : ' ')).join('').trim() };
      if (render) {
        const base = page.getViewport({ scale: 1 });
        const view = page.getViewport({ scale: Math.min(2, 1600/Math.max(base.width, base.height)) });
        const canvas = document.createElement('canvas');
        canvas.width = Math.ceil(view.width); canvas.height = Math.ceil(view.height);
        await page.render({ canvasContext: canvas.getContext('2d'), viewport: view }).promise;
        result.image = canvas.toDataURL('image/jpeg', .86);
        canvas.width = canvas.height = 0;
      }
      pages.push(result); page.cleanup();
    }
    return { pages, total: doc.numPages };
  } finally { await task.destroy(); }
}
