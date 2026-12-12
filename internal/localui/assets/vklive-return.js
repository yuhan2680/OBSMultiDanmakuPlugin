"use strict";
// Keep this document independent of console scripts, cookies and storage.
(() => {
    const hash = location.hash.substring(1);
    const query = location.search.substring(1);
    history.replaceState(null, "", location.pathname);
    const lang = navigator.language.toLowerCase();
    const zh = lang.startsWith("zh");
    const traditional = /^zh-(tw|hk|mo|hant)/.test(lang);
    const raw = hash && !query
        ? hash
        : !hash &&
            new URLSearchParams(query).has("error") &&
            !new URLSearchParams(query).has("access_token")
            ? query
            : "";
    const send = async () => {
        if (!raw || raw.length > 16384 || location.pathname !== "/oauth/vklive")
            return false;
        try {
            const r = await fetch("/oauth/vklive", {
                method: "POST",
                cache: "no-store",
                credentials: "omit",
                mode: "same-origin",
                redirect: "error",
                referrerPolicy: "same-origin",
                headers: {
                    "Content-Type": "application/x-www-form-urlencoded",
                    "X-VK-Callback": "1",
                },
                body: raw,
            });
            return r.status === 204;
        }
        catch {
            return false;
        }
    };
    const pending = send();
    addEventListener("DOMContentLoaded", async () => {
        const ok = await pending;
        const label = document.querySelector("#vk-result");
        if (label)
            label.textContent = ok
                ? !zh
                    ? "Return to the local console to check the authorization result. You can close this tab."
                    : traditional
                        ? "請回到本機控制台查看授權結果。可以關閉此分頁。"
                        : "请回到本机控制台查看授权结果。可以关闭此页。"
                : !zh
                    ? "The response is invalid or expired. Start authorization again in the local console."
                    : traditional
                        ? "回呼無效或已過期，請從本機控制台重新授權。"
                        : "回调无效或已过期，请在本机控制台重新授权。";
    }, { once: true });
})();
