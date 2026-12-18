import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
	base: '/vendor/queue-go/',
	publicDir: false,
	plugins: [react(), tailwindcss()],
	build: {
		outDir: '../dist',
		emptyOutDir: true,
		cssCodeSplit: false,
		rolldownOptions: {
			input: 'src/main.tsx',
			output: {
				entryFileNames: 'app.js',
				assetFileNames: '[name][extname]',
				codeSplitting: false,
			},
		},
	},
});
