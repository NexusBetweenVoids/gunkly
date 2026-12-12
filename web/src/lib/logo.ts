// Turns any image the browser can show (SVG, WebP, JPEG, ...) into a small PNG for the server, which
// accepts nothing else. Read through a data: URL, the only kind the CSP allows for images.
const MAX_W = 256;
const MAX_H = 128;
const MAX_BYTES = 64 * 1024; // as the server's limit

/** The picked file as base64 PNG; throws if it is not an image. */
export async function logoPng(file: File): Promise<string> {
  const url = await new Promise<string>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(r.result as string);
    r.onerror = () => reject(new Error('unreadable file'));
    r.readAsDataURL(file);
  });
  const img = new Image();
  img.src = url;
  await img.decode();
  // An SVG without a size of its own reports 0: draw it square.
  const w = img.naturalWidth || MAX_H;
  const h = img.naturalHeight || MAX_H;
  const vector = file.type === 'image/svg+xml';
  const canvas = document.createElement('canvas');
  for (let fit = Math.min(MAX_W / w, MAX_H / h, vector ? Infinity : 1); ; fit /= 2) {
    canvas.width = Math.max(1, Math.round(w * fit));
    canvas.height = Math.max(1, Math.round(h * fit));
    canvas.getContext('2d')?.drawImage(img, 0, 0, canvas.width, canvas.height);
    const b64 = canvas.toDataURL('image/png').split(',')[1] ?? '';
    if (b64.length * 0.75 <= MAX_BYTES || canvas.height < 32) return b64;
  }
}
