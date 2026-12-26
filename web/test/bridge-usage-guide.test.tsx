import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { BridgeUsageGuide, type BridgeGuideMode } from "../src/pages/bridge/bridge-usage-guide";
import type { BridgeReleaseManifest } from "../src/services/api/bridge";

const baseUrl = "https://releases.example.test/client";
const release: BridgeReleaseManifest = {
    version: "9.8.7",
    baseUrl,
    installScript: `${baseUrl}/install.sh`,
    windowsScript: `${baseUrl}/install.ps1`,
    checksumsUrl: `${baseUrl}/SHA256SUMS`,
    downloadReady: true,
    artifacts: ["windows", "darwin", "linux"].map((platform) => ({
        platform,
        arch: platform === "darwin" ? "arm64" : "amd64",
        label: platform,
        format: "zip",
        filename: `${platform}.zip`,
        url: `${baseUrl}/${platform}.zip`,
    })),
};

function render(mode: BridgeGuideMode, manifest?: BridgeReleaseManifest) {
    return renderToStaticMarkup(<BridgeUsageGuide origin="https://studio.example.test" release={manifest} mode={mode} onOpenPreview={() => {}} onOpenPair={() => {}} />);
}

for (const mode of ["desktop", "cli"] as const) {
    test(`${mode}: without a published download, offer source instructions instead of a guessed installer`, () => {
        for (const manifest of [undefined, { ...release, downloadReady: false }]) {
            const html = render(mode, manifest);
            expect(html).toContain("从源码构建 CLI");
            expect(html).toContain("/docs/content/docs/overview/bridge-cli.mdx");
            expect(html).not.toContain(baseUrl);
            expect(html).not.toContain(release.version);
            expect(html).not.toMatch(/install\.(sh|ps1)|SHA256SUMS|\/bridge\/releases\//);
        }
    });

    test(`${mode}: published downloads use the configured release`, () => {
        const html = render(mode, release);
        expect(html).toContain(`v${release.version}`);
        expect(html).toMatch(/https:\/\/releases\.example\.test\/client\/install\.(sh|ps1)/);
        expect(html).not.toContain("从源码构建 CLI");
        if (mode === "desktop") {
            expect(html).toContain(release.checksumsUrl);
            expect(release.artifacts.some(({ url }) => html.includes(url))).toBe(true);
        }
    });
}
