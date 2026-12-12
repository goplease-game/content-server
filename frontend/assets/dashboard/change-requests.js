window.dashboardComponents['change-requests'] = function changeRequestsComponent() {
    return {
        loading: false,
        error: null,
        data: {
            data: [],
            count: 0,
        },
        filters: {
            status: 'pending',
        },
        pagination: {
            page: 1,
            per_page: 20,
        },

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

        // readFromURL takes the page from the URL's query, so a link or a
        // reload shows the same page.
        readFromURL() {
            const page = parseInt(new URL(window.location.href).searchParams.get('page') || '', 10);
            this.pagination.page = Number.isFinite(page) && page > 0 ? page : 1;
        },

        // writeToURL keeps the page in the URL's query, but for the first.
        writeToURL() {
            const url = new URL(window.location.href);
            if (this.pagination.page === 1) url.searchParams.delete('page');
            else url.searchParams.set('page', String(this.pagination.page));

            window.history.replaceState(window.history.state, '', url.toString());
        },

        scrollToTop() {
            if (window.scrollY > 80) {
                window.scrollTo({ top: 0, behavior: 'smooth' });
            }
        },

        async gotoPage(page) {
            page = Math.min(Math.max(page, 1), this.totalPages);
            if (page === this.pagination.page) return;

            this.pagination.page = page;
            this.scrollToTop();
            await this.loadData();
        },

        // review modal state
        selectedReq: null,
        diffLoading: false,
        diffError: null,
        diff: { diff: [] },

        rejectMode: false,
        reviewNote: '',

        actionLoading: false,
        actionType: null, // 'apply' | 'reject'

        get diffRows() {
            const fields = this.diff?.diff && Array.isArray(this.diff.diff) ? this.diff.diff : [];

            return fields.map((field) => ({
                key: field.key,
                type: field.type,
                hasDiff: !!(field.diff && field.diff !== ''),
                current: this.renderValue(field, 'current'),
                proposed: this.renderValue(field, 'proposed'),
            }));
        },

        renderValue(field, side) {
            // If field has diff property and it's not empty, show diff
            if (field.diff && field.diff !== '') {
                const html = (field.diff || '').replace(/\n/g, '<br/>');
                return { kind: 'diff', html: html };
            }

            const value = field[side];
            if (value === null || value === undefined || value === '') {
                return { kind: 'text', text: '' };
            }

            switch (field.type) {
                case 'image':
                    return { kind: 'image', src: `/files/${value}/?preview`, alt: 'preview' };
                case 'list':
                    const items = Array.isArray(value) ? value : [];
                    // Check if items are objects
                    const hasObjects = items.length > 0 && typeof items[0] === 'object' && items[0] !== null;

                    if (hasObjects) {
                        // Convert objects to key-value pairs
                        return {
                            kind: 'list-objects',
                            items: items.map(item => {
                                if (typeof item === 'object' && item !== null) {
                                    return Object.entries(item)
                                        .filter(([key, val]) => val !== null && val !== undefined && val !== '')
                                        .map(([key, val]) => `${key}: ${val}`)
                                        .join(', ');
                                }
                                return String(item);
                            })
                        };
                    }

                    return { kind: 'list', items: items };
                case 'text':
                default:
                    return { kind: 'text', text: String(value) };
            }
        },

        async init() {
            this.readFromURL();
            await this.loadData();
        },

        async loadData() {
            if (this.pagination.page < 1) this.pagination.page = 1;

            this.loading = true;
            this.error = null;

            try {
                const params = new URLSearchParams({
                    page: this.pagination.page,
                    per_page: this.pagination.per_page,
                    ...this.filters,
                });

                const response = await fetch(`/api/change-requests/?${params}`);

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
                console.error('Error loading data:', error);
                this.error = 'Failed to load data. Please try again.';
            } finally {
                this.loading = false;
            }
        },

        resetReviewState() {
            this.selectedReq = null;
            this.diffLoading = false;
            this.diffError = null;
            this.diff = { diff: [] };
            this.rejectMode = false;
            this.reviewNote = '';
            this.actionLoading = false;
            this.actionType = null;
        },

        async openReview(req) {
            this.resetReviewState();
            this.selectedReq = req;

            // open modal
            this.$refs.reviewModal.showModal();

            // load diff
            await this.loadDiff(req.id);
        },

        async loadDiff(id) {
            this.diffLoading = true;
            this.diffError = null;
            this.diff = { diff: [] };

            try {
                const resp = await fetch(`/api/change-requests/${id}/diff/`);
                if (!resp.ok) throw new Error(`HTTP error! status: ${resp.status}`);

                const payload = await resp.json();
                this.diff.diff = Array.isArray(payload?.diff) ? payload.diff : [];
            } catch (e) {
                console.error('Error loading diff:', e);
                this.diffError = 'Failed to load diff. Please try again.';
            } finally {
                this.diffLoading = false;
            }
        },

        closeModal() {
            this.$refs.reviewModal.close();
        },

        removeSelectedRow() {
            const id = this.selectedReq?.id;
            if (!id) return;
            this.data.data = this.data.data.filter((x) => x.id !== id);
            this.data.count = Math.max(0, (this.data.count ?? 0) - 1);

            // The page emptied: show the one before, or what moved up.
            if (this.data.data.length === 0 && this.data.count > 0) {
                this.loadData();
            }
        },

        async applySelected() {
            const id = this.selectedReq?.id;
            if (!id || this.actionLoading) return;

            this.actionLoading = true;
            this.actionType = 'apply';

            try {
                const resp = await fetch(`/api/change-requests/${id}/apply/`, { method: 'PUT' });
                if (resp.status !== 200) throw new Error(`HTTP error! status: ${resp.status}`);

                this.removeSelectedRow();
                this.closeModal();
            } catch (e) {
                console.error('Error applying changes:', e);
                this.diffError = 'Failed to apply changes. Please try again.';
            } finally {
                this.actionLoading = false;
                this.actionType = null;
            }
        },

        startReject() {
            this.rejectMode = true;
            this.reviewNote = '';
        },

        cancelReject() {
            this.rejectMode = false;
            this.reviewNote = '';
        },

        async submitReject() {
            const id = this.selectedReq?.id;
            if (!id || this.actionLoading) return;

            this.actionLoading = true;
            this.actionType = 'reject';

            try {
                const body = {};
                const note = (this.reviewNote ?? '').trim();
                if (note) body.note = note;

                const resp = await fetch(`/api/change-requests/${id}/reject/`, {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(body),
                });

                if (resp.status !== 200) throw new Error(`HTTP error! status: ${resp.status}`);

                this.removeSelectedRow();
                this.closeModal();
            } catch (e) {
                console.error('Error rejecting changes:', e);
                this.diffError = 'Failed to reject changes. Please try again.';
            } finally {
                this.actionLoading = false;
                this.actionType = null;
            }
        },
    };
};