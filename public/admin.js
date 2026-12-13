// The letter editor: the preview follows the text, the button says what it
// will do. Without this script the page still works: "Mettre à jour l'aperçu"
// re-renders it on the server.
(() => {
    'use strict';
    // Touching the date or the time means "at that moment" (edit and letter pages).
    document.addEventListener('focusin', e => {
        if (e.target.name !== 'at_date' && e.target.name !== 'at_time') return;
        const at = e.target.form?.querySelector('input[name="when"][value="at"]');
        if (at && !at.checked) { at.checked = true; at.dispatchEvent(new Event('change', { bubbles: true })); }
    });

    // A form that deletes asks first (subscribers page). The CSP forbids an
    // inline onclick; without this script the button deletes directly.
    document.addEventListener('submit', e => {
        const question = e.target.dataset?.confirm;
        if (question && !window.confirm(question)) e.preventDefault();
    });

    const form = document.getElementById('redaction');
    if (!form) return;

    const subject = form.elements.subject;
    const body = form.elements.body;
    const outSubject = document.getElementById('apercu-objet');
    const outBody = document.getElementById('apercu-corps');
    const save = document.getElementById('enregistrer');
    const refresh = document.getElementById('previsualiser');
    if (refresh) refresh.hidden = true;

    // The policy requires Trusted Types for HTML sinks. The HTML comes from
    // our own Markdown renderer, which escapes any HTML typed in the text.
    const policy = window.trustedTypes?.createPolicy('apercu-lettre', { createHTML: s => s }) ?? { createHTML: s => s };

    subject.addEventListener('input', () => { outSubject.textContent = subject.value.trim() || 'Sans objet'; });

    let timer = null, last = null;
    const render = async () => {
        const text = body.value;
        if (text === last) return;
        last = text;
        if (!text.trim()) {
            outBody.replaceChildren(Object.assign(document.createElement('p'), { className: 'attente', textContent: 'Le texte apparaît ici à mesure qu\'il est écrit.' }));
            return;
        }
        try {
            const res = await fetch(form.dataset.apercu, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ body: text }) });
            if (!res.ok) throw new Error(String(res.status));
            const data = await res.json();
            if (text === body.value) outBody.innerHTML = policy.createHTML(data.html);
        } catch (e) {
            last = null;
            if (refresh) refresh.hidden = false;
        }
    };
    body.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(render, 300); });

    // The submit button names what happens: save, send, schedule.
    const labels = JSON.parse(save.dataset.labels || '{}');
    const label = () => {
        const when = form.querySelector('input[name="when"]:checked')?.value || 'draft';
        save.textContent = labels[when.split(':')[0]] || labels.draft;
        save.classList.toggle('envoi', when !== 'draft');
    };
    form.addEventListener('change', e => { if (e.target.name === 'when') label(); });
    label();
})();

// The LinkedIn post of a relevé: the preview, the count and the rules follow
// the text. Nodes rather than HTML: nothing typed is ever parsed as markup.
(() => {
    'use strict';
    const form = document.getElementById('linkedin');
    if (!form) return;

    const text = form.elements.body;
    const preview = document.getElementById('linkedin-apercu');
    const count = document.getElementById('linkedin-compte');
    const rules = document.getElementById('linkedin-regles');
    const url = form.dataset.url;
    const limit = Number(form.dataset.limit);
    const FOLD = 210;
    let open = false;

    // Three lines or about 210 characters, at a word boundary, as LinkedIn does.
    const fold = s => {
        let nl = -1;
        for (let i = 0; i < 3; i++) { nl = s.indexOf('\n', nl + 1); if (nl < 0) break; }
        if (nl >= 0 && nl < FOLD) return nl;
        if (s.length <= FOLD) return -1;
        const space = s.lastIndexOf(' ', FOLD);
        return space > 0 ? space : FOLD;
    };
    const withTags = s => s.split(/((?:^|\s)#[\p{L}\p{N}_]+)/u).map((part, i) => {
        if (i % 2 === 0) return document.createTextNode(part);
        const space = part.match(/^\s*/)[0];
        return [document.createTextNode(space), Object.assign(document.createElement('span'), { className: 'tag', textContent: part.slice(space.length) })];
    }).flat();

    const render = () => {
        const s = text.value;
        const length = [...s].length;
        count.textContent = length;
        const at = fold(s);
        if (at < 0 || open) {
            preview.replaceChildren(...withTags(s));
        } else {
            const more = Object.assign(document.createElement('span'), { className: 'plus', textContent: '… voir plus' });
            more.addEventListener('click', () => { open = true; render(); });
            preview.replaceChildren(...withTags(s.slice(0, at).trimEnd()), more);
        }
        const paragraphs = s.trim().split(/\n\s*\n/);
        const body = paragraphs.slice(0, -1).join('\n');
        const checks = [
            [s.trim() !== '', 'Un texte'],
            [length <= limit, `Sous la limite de ${limit} caractères`],
            [!/(^|\s)#[\p{L}\p{N}_]/u.test(body), 'Les hashtags seulement dans le dernier paragraphe'],
            [!/^\s*(→|->|➡|▶)/m.test(s), 'Pas de liste à flèches'],
            [s.includes(url), 'Le lien du relevé dans le texte (sinon, en premier commentaire)'],
        ];
        rules.replaceChildren(...checks.map(([ok, label]) => Object.assign(document.createElement('li'), { className: ok ? 'ok' : 'non', textContent: label })));
    };
    text.addEventListener('input', () => { open = false; render(); });

    const copy = (button, value, done) => {
        button.hidden = false;
        button.addEventListener('click', () => navigator.clipboard.writeText(value()).then(() => { button.textContent = done; }));
    };
    copy(document.getElementById('linkedin-copier'), () => text.value, 'Copié');
    copy(document.getElementById('linkedin-copier-lien'), () => url, 'Lien copié');
    render();
})();
