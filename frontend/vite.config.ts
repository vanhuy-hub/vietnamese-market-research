import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // WeMap token là client token và sẽ xuất hiện trong bundle trình duyệt.
  // loadEnv với prefix rỗng cho phép giữ tên WEMAP_ACCESS_TOKEN hiện có.
  const env = loadEnv(mode, process.cwd(), '')

  return {
    define: {
      'import.meta.env.WEMAP_ACCESS_TOKEN': JSON.stringify(
        env.WEMAP_ACCESS_TOKEN ?? '',
      ),
    },
    plugins: [
      react({
        babel: {
          plugins: [['babel-plugin-react-compiler']],
        },
      }),
    ],
  }
})
