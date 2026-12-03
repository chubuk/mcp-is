// Plans — тарифы и оплата: админ-вкладка (CRUD, сброс триала, расхождения цены)
// и модалка тарифа магазина (usage, выбор тарифа, confirmation_url).
const Plans = {
    _plansCache: null,

    async plans(force) {
        if (this._plansCache && !force) return this._plansCache;
        const res = await API.get('/api/plans');
        this._plansCache = (res && res.ok) ? res.data : [];
        return this._plansCache;
    },

    fmtMoney(v) {
        return Number(v || 0).toLocaleString('ru-RU') + ' ₽/мес';
    },

    fmtLimit(v) {
        return Number(v || 0) === 0 ? 'безлимит' : Number(v).toLocaleString('ru-RU') + ' вызовов/мес';
    },

    // ============ АДМИН: /admin/plans ============

    async render() {
        const plans = await this.plans(true);
        const rows = plans.map(p => `
            <tr>
                <td data-label="Тариф"><strong>${esc(p.name)}</strong>${p.is_default ? ' <span style="color:var(--muted,#707070)">(по умолчанию)</span>' : ''}</td>
                <td data-label="Цена">${this.fmtMoney(p.price)}</td>
                <td data-label="Лимит">${this.fmtLimit(p.monthly_limit)}</td>
                <td data-label="Инструменты">${p.allowed_tools ? '<code style="font-size:12px">' + esc(p.allowed_tools) + '</code>' : 'все'}</td>
                <td data-label="Порядок">${esc(p.sort_order)}</td>
                <td data-label="">
                    <button class="btn btn--ghost btn--sm" onclick="Plans.editForm('${esc(p.id)}')">✏️ Ред.</button>
                    <button class="btn btn--danger btn--sm" onclick="Plans.remove('${esc(p.id)}')">🗑️</button>
                </td>
            </tr>`).join('');

        return `
            <div class="page-header">
                <div>
                    <h1>Тарифы</h1>
                    <p class="desc">Тарифная сетка приложения. Правки цены не перепевыставляют активные счета — новая цена попадает в счёт при следующем создании/смене тарифа.</p>
                </div>
                <button class="btn btn--primary" onclick="Plans.showForm()">+ Добавить тариф</button>
            </div>

            <div id="plan-form" style="display:none" class="card">
                <div class="card__title" id="plan-form-title">Новый тариф</div>
                <div id="plan-form-alert"></div>
                <input type="hidden" id="plan-id">
                <div class="form-group"><label>Название *</label><input type="text" id="plan-name" placeholder="Старт"></div>
                <div class="form-group"><label>Цена, ₽/мес (0 = billing отключён)</label><input type="number" id="plan-price" min="0" value="0"></div>
                <div class="form-group"><label>Лимит вызовов/мес (0 = безлимит)</label><input type="number" id="plan-limit" min="0" value="0"></div>
                <div class="form-group"><label>Доступные инструменты (CSV имён или префиксов со *, пусто = все)</label>
                    <input type="text" id="plan-tools" placeholder="list_*, get_*, update_product">
                </div>
                <div class="form-group"><label>Порядок сортировки</label><input type="number" id="plan-sort" value="100"></div>
                <div class="form-group"><label><input type="checkbox" id="plan-default"> Тариф по умолчанию (для новых магазинов)</label></div>
                <div style="display:flex;gap:8px">
                    <button class="btn btn--primary" onclick="Plans.save()">💾 Сохранить</button>
                    <button class="btn btn--ghost" onclick="Plans.hideForm()">Отмена</button>
                </div>
            </div>

            <div class="card">
                <div class="table-wrap">
                <table class="table">
                    <thead><tr><th>Тариф</th><th>Цена</th><th>Лимит</th><th>Инструменты</th><th>Порядок</th><th></th></tr></thead>
                    <tbody>${rows || '<tr><td colspan="6" class="empty">Тарифы не заданы</td></tr>'}</tbody>
                </table>
                </div>
            </div>

            <div class="card">
                <div class="card__title">Сброс триала</div>
                <p class="desc">Позволяет магазину пройти 7-дневный триал повторно. Работает только для неоплаченных магазинов (оплаченный период защищён).</p>
                <div class="form-group"><label>insales_id магазина</label><input type="text" id="trial-insales-id" placeholder="6237723"></div>
                <div id="trial-reset-alert"></div>
                <button class="btn btn--secondary" onclick="Plans.resetTrial()">Сбросить триал</button>
            </div>

            <div class="card">
                <div class="card__title">Расхождения цены</div>
                <p class="desc">Магазины, у которых сумма действующего счёта не совпадает с ценой назначенного тарифа (после правки тарифа).</p>
                <div id="stale-list"><em style="color:var(--muted,#707070)">Загрузка...</em></div>
            </div>`;
    },

    bind() {
        this.loadStale();
    },

    async loadStale() {
        const el = document.getElementById('stale-list');
        if (!el) return;
        const res = await API.get('/api/admin/billing/stale');
        if (!res || !res.ok) { el.innerHTML = '<em>Ошибка загрузки</em>'; return; }
        const rows = (res.data || []);
        // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
        el.innerHTML = rows.length === 0
            ? '<em style="color:var(--muted,#707070)">Расхождений нет</em>'
            : `<div class="table-wrap"><table class="table">
                <thead><tr><th>Магазин</th><th>Тариф</th><th>Цена тарифа</th><th>Сумма счёта</th></tr></thead>
                <tbody>${rows.map(r => `<tr>
                    <td>${esc(r.shop_url)}</td><td>${esc(r.plan_name)}</td>
                    <td>${this.fmtMoney(r.plan_price)}</td><td>${this.fmtMoney(r.charge_price)}</td>
                </tr>`).join('')}</tbody></table></div>`;
    },

    showForm(id, p) {
        document.getElementById('plan-form-title').textContent = id ? 'Редактирование тарифа' : 'Новый тариф';
        document.getElementById('plan-id').value = id || '';
        document.getElementById('plan-name').value = p ? p.name : '';
        document.getElementById('plan-price').value = p ? p.price : 0;
        document.getElementById('plan-limit').value = p ? p.monthly_limit : 0;
        document.getElementById('plan-tools').value = p ? p.allowed_tools : '';
        document.getElementById('plan-sort').value = p ? p.sort_order : 100;
        document.getElementById('plan-default').checked = p ? !!p.is_default : false;
        document.getElementById('plan-form-alert').innerHTML = '';
        document.getElementById('plan-form').style.display = 'block';
    },

    async editForm(id) {
        const plans = await this.plans(true);
        this.showForm(id, plans.find(p => p.id === id));
    },

    hideForm() {
        document.getElementById('plan-form').style.display = 'none';
    },

    async save() {
        const id = document.getElementById('plan-id').value;
        const body = App.readFields({
            name: ['plan-name', 'trim'],
            price: ['plan-price', 'int'],
            monthly_limit: ['plan-limit', 'int'],
            allowed_tools: ['plan-tools', 'trim'],
            sort_order: ['plan-sort', 'int'],
            is_default: ['plan-default', 'bool'],
        });
        const res = id
            ? await API.put('/api/admin/plans/' + id, body)
            : await API.post('/api/admin/plans', body);
        if (res && res.ok) {
            this._plansCache = null;
            App.navigate('/admin/plans');
        } else {
            document.getElementById('plan-form-alert').innerHTML =
                '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    async remove(id) {
        if (!confirm('Удалить тариф?')) return;
        const res = await API.del('/api/admin/plans/' + id);
        if (!res || !res.ok) {
            alert(res ? res.data.error : 'Ошибка');
            return;
        }
        this._plansCache = null;
        App.navigate('/admin/plans');
    },

    async resetTrial() {
        const insalesID = document.getElementById('trial-insales-id').value.trim();
        const el = document.getElementById('trial-reset-alert');
        if (!insalesID) { el.innerHTML = '<div class="alert alert--error">Укажите insales_id</div>'; return; }
        const res = await API.post('/api/admin/trials/reset', { insales_id: insalesID });
        el.innerHTML = res && res.ok
            ? '<div class="alert alert--success">Триал сброшен. Новый триал-счёт создастся при следующем входе магазина.</div>'
            : '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
    },

    // ============ МОДАЛКА ТАРИФА МАГАЗИНА (shops.js) ============

    async showShopModal(shopID) {
        const modal = document.getElementById('plan-modal');
        const result = document.getElementById('plan-modal-result');
        modal.style.display = 'block';
        result.innerHTML = '<div class="alert alert--info">Загрузка тарифа...</div>';

        const [infoRes, plans] = await Promise.all([API.get(`/api/shops/${shopID}/plan`), this.plans(false)]);
        if (!infoRes || !infoRes.ok) {
            result.innerHTML = '<div class="alert alert--error">' + esc(infoRes ? infoRes.data.error : 'Ошибка') + '</div>';
            return;
        }
        const d = infoRes.data;
        const plan = d.plan || {};
        const next = d.next_plan;
        const limit = Number(plan.monthly_limit || 0);
        const used = Number(d.used || 0);
        const pct = limit > 0 ? Math.min(100, Math.round(used / limit * 100)) : 0;
        const overageState = !limit ? '' : d.overage_used
            ? (d.clean_months >= 1 ? 'доступна' : `заблокирована до ${esc(d.overage_used.slice(0, 7))}`) // usage месяц
            : 'доступна';

        const options = plans
            .filter(p => Number(p.price) > 0)
            .map(p => `<option value="${esc(p.id)}" ${plan.id === p.id ? 'selected' : ''}>${esc(p.name)} — ${this.fmtMoney(p.price)} (${this.fmtLimit(p.monthly_limit)})</option>`)
            .join('');

        const confURL = this._confURL(shopID);
        // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
        result.innerHTML = `
            <div class="alert alert--${d.billing && d.billing.status === 'active' ? 'success' : 'error'}">
                Подписка: ${d.billing && d.billing.status === 'active' ? 'активна' : 'не оплачена'}
                ${d.billing && d.billing.until ? '· до ' + esc(String(d.billing.until).slice(0, 10)) : ''}
                ${d.trial_used && d.trial_until ? '<br><small>Триал использован до ' + esc(String(d.trial_until).slice(0, 10)) + '</small>' : ''}
            </div>
            ${limit ? `<p><strong>Вызовы за ${esc(d.month)}:</strong> ${used.toLocaleString('ru-RU')} / ${limit.toLocaleString('ru-RU')} (${pct}%)${limit ? ' · переполоса +20%: ' + overageState : ''}</p>
            <div style="background:var(--border,#eee);height:8px;border-radius:4px;overflow:hidden;margin:8px 0">
                <div style="width:${pct}%;height:100%;background:${pct >= 100 ? 'var(--danger,#e74c3c)' : 'var(--success,#27ae60)'}"></div>
            </div>` : `<p><strong>Текущий тариф:</strong> ${esc(plan.name)} — безлимит.</p>`}
            ${next ? `<div class="alert alert--info">С ${esc(String(next.applies_at || d.billing && d.billing.until || '').slice(0, 10))} вступит тариф «${esc(next.name)}».</div>` : ''}
            ${confURL ? `<div class="alert alert--warning">Счёт ожидает подтверждения — <a href="${esc(confURL)}" target="_blank" rel="noopener">перейдите к оплате в админке InSales</a>.</div>` : ''}
            <div class="form-group">
                <label>Сменить тариф (цена — со следующего платежа, лимиты/функции — вместе с ней)</label>
                <select id="plan-select" style="width:100%">${options}</select>
            </div>
            <div id="plan-switch-alert"></div>
            <button class="btn btn--primary" onclick="Plans.switchPlan('${esc(shopID)}')">Сменить тариф</button>`;

        modal.dataset.planId = shopID;
    },

    // confirmation_url предыдущего переключения (SPA помнит между открытиями модалки)
    _confURL(shopID) {
        this._conf = this._conf || {};
        return this._conf[shopID] || '';
    },

    async switchPlan(shopID) {
        const planID = document.getElementById('plan-select').value;
        const el = document.getElementById('plan-switch-alert');
        el.innerHTML = '<div class="alert alert--info">Меняем тариф в InSales...</div>';
        const res = await API.post(`/api/shops/${shopID}/plan`, { plan_id: planID });
        if (res && res.ok) {
            if (res.data.confirmation_url) {
                this._conf = this._conf || {};
                this._conf[shopID] = res.data.confirmation_url;
            }
            el.innerHTML = `<div class="alert alert--success">${esc(res.data.note)}
                ${res.data.confirmation_url ? ` <a href="${esc(res.data.confirmation_url)}" target="_blank" rel="noopener">Подтвердить счёт в InSales →</a>` : ''}</div>`;
        } else {
            el.innerHTML = '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    closeShopModal() {
        document.getElementById('plan-modal').style.display = 'none';
    },
};
