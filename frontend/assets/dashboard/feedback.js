window.dashboardComponents['feedback'] = function feedbackComponent() {
    return {
        loading: false,
        error: null,
        data: {
            data: [],
            count: 0,
        },
        filters: {
            // 'false' lists unresolved feedback, 'true' resolved, '' all.
            resolved: 'false',
            source: '',
            search: '',
        },
        statuses: [
            { value: 'false', label: 'Unresolved' },
            { value: 'true', label: 'Resolved' },
            { value: '', label: 'All' },
        ],
        // IDs of feedback being marked resolved or not.
        updating: {},
        pagination: {
            page: 1,
            per_page: 25,
        },

        // details modal state
        selected: null,
        gameLog: [],
        gameLogLoading: false,
        gameLogError: null,
        showTags: false,

        get totalPages() {
            return Math.max(1, Math.ceil(this.data.count / this.pagination.per_page));
        },

        // pageButtons are the pages around the current one, between the
        // first and the last, which have buttons of their own.
        get pageButtons() {
            const start = Math.max(2, this.pagination.page - 3);
            const end = Math.min(this.totalPages - 1, this.pagination.page + 3);

            const btns = [];
            for (let p = start; p <= end; p++) btns.push(p);
            return btns;
        },

        get showLeftDots() {
            return this.pageButtons.length > 0 && this.pageButtons[0] > 2;
        },

        get showRightDots() {
            const btns = this.pageButtons;
            return btns.length > 0 && btns[btns.length - 1] < this.totalPages - 1;
        },

        async init() {
            this.readFromURL();
            await this.loadData();
        },

        // readFromURL takes the page and the filters from the URL's query,
        // so a link or a reload shows the same list.
        readFromURL() {
            const q = new URL(window.location.href).searchParams;

            const page = parseInt(q.get('page') || '', 10);
            this.pagination.page = Number.isFinite(page) && page > 0 ? page : 1;

            const resolved = q.get('resolved');
            if (this.statuses.some((s) => s.value === resolved)) this.filters.resolved = resolved;
            const source = q.get('source');
            if (source === 'match' || source === 'main_menu') this.filters.source = source;
            this.filters.search = q.get('search') ?? '';
        },

        // writeToURL keeps the page and the filters in the URL's query,
        // leaving out what is the default.
        writeToURL() {
            const url = new URL(window.location.href);
            const set = (key, value, def) => {
                if (value === def) url.searchParams.delete(key);
                else url.searchParams.set(key, String(value));
            };

            set('page', this.pagination.page, 1);
            set('resolved', this.filters.resolved, 'false');
            set('source', this.filters.source, '');
            set('search', this.filters.search.trim(), '');

            window.history.replaceState(window.history.state, '', url.toString());
        },

        scrollToTop() {
            if (window.scrollY > 80) {
                window.scrollTo({ top: 0, behavior: 'smooth' });
            }
        },

        async loadData() {
            if (this.pagination.page < 1) this.pagination.page = 1;

            this.loading = true;
            this.error = null;

            try {
                const params = new URLSearchParams({
                    page: this.pagination.page,
                    per_page: this.pagination.per_page,
                });
                if (this.filters.resolved) params.set('resolved', this.filters.resolved);
                if (this.filters.source) params.set('source', this.filters.source);
                const search = this.filters.search.trim();
                if (search) params.set('search', search);

                const response = await fetch(`/api/feedback/?${params}`);
                if (!response.ok) {
                    throw new Error(`HTTP error! status: ${response.status}`);
                }

                const payload = await response.json();
                this.data = {
                    data: Array.isArray(payload.data) ? payload.data : [],
                    count: payload.count ?? 0,
                };

                // Past the last page, such as from an old link: show the last.
                if (this.pagination.page > this.totalPages) {
                    this.pagination.page = this.totalPages;
                    return await this.loadData();
                }

                this.writeToURL();
            } catch (error) {
                console.error('Error loading feedback:', error);
                this.error = 'Failed to load feedback. Please try again.';
            } finally {
                this.loading = false;
            }
        },

        async setStatus(value) {
            if (this.filters.resolved === value) return;
            this.filters.resolved = value;
            await this.applyFilters();
        },

        // setResolved marks fb resolved or not. A row the list's status
        // filter no longer keeps leaves it.
        async setResolved(fb, resolved) {
            if (this.updating[fb.id]) return;
            this.updating[fb.id] = true;
            this.error = null;

            try {
                const resp = await fetch(`/api/feedback/${fb.id}/`, {
                    method: 'PATCH',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ resolved }),
                });
                if (!resp.ok) throw new Error(`HTTP error! status: ${resp.status}`);

                fb.resolved = resolved;
                if (this.selected?.id === fb.id) this.selected.resolved = resolved;

                if (this.filters.resolved !== '' && this.filters.resolved !== String(resolved)) {
                    this.data.data = this.data.data.filter((x) => x.id !== fb.id);
                    this.data.count = Math.max(0, this.data.count - 1);
                    // The page emptied: show the one before, or what moved up.
                    if (this.data.data.length === 0 && this.data.count > 0) {
                        this.pagination.page = Math.min(this.pagination.page, this.totalPages);
                        await this.loadData();
                    }
                }
            } catch (e) {
                console.error('Error updating feedback:', e);
                alert('Failed to update the feedback. Please try again.');
            } finally {
                delete this.updating[fb.id];
            }
        },

        async applyFilters() {
            this.pagination.page = 1;
            await this.loadData();
        },

        async gotoPage(page) {
            page = Math.min(Math.max(page, 1), this.totalPages);
            if (page === this.pagination.page) return;

            this.pagination.page = page;
            this.scrollToTop();
            await this.loadData();
        },

        sourceLabel(source) {
            return { main_menu: 'Main menu', match: 'Match' }[source] || source;
        },

        fileURL(id, preview = false) {
            return `/files/${id}/` + (preview ? '?preview' : '');
        },

        async open(fb) {
            this.selected = fb;
            this.gameLog = [];
            this.gameLogError = null;
            this.$refs.detailsModal.showModal();

            if (fb.game_log_id) {
                await this.loadGameLog(fb.game_log_id);
            }
        },

        onClose() {
            this.selected = null;
            this.gameLog = [];
            this.gameLogError = null;
            this.gameLogLoading = false;
        },

        async loadGameLog(id) {
            this.gameLogLoading = true;
            try {
                const resp = await fetch(this.fileURL(id));
                if (!resp.ok) throw new Error(`HTTP error! status: ${resp.status}`);

                const entries = await resp.json();
                // The modal may have been closed or opened for another one.
                if (this.selected?.game_log_id !== id) return;
                this.gameLog = Array.isArray(entries) ? entries : [];
            } catch (e) {
                console.error('Error loading game log:', e);
                this.gameLogError = 'Failed to load the game log.';
            } finally {
                this.gameLogLoading = false;
            }
        },

        // logText is a game log line as it reads: the server tags units and
        // players by ID, such as <player id="p1">you</player>.
        logText(text) {
            if (this.showTags) return text;
            return String(text ?? '').replace(/<[^>]*>/g, '');
        },

        logTime(time) {
            const d = new Date(time);
            if (isNaN(d)) return '';
            return d.toLocaleTimeString('en-GB', { hour12: false });
        },
    };
};
