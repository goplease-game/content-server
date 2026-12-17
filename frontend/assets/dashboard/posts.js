// Posts are what the game client shows players: announcements and
// changelogs. The list has the scheduled ones too.
window.dashboardComponents['posts'] = function postsComponent() {
    return {
        loading: false,
        error: null,
        data: {
            data: [],
            count: 0,
        },
        filters: {
            // '' lists all kinds.
            kind: '',
        },
        kinds: [
            { value: '', label: 'All' },
            { value: 'announcement', label: 'Announcements' },
            { value: 'changelog', label: 'Changelogs' },
        ],
        // IDs of posts being deleted.
        deleting: {},
        pagination: {
            page: 1,
            per_page: 25,
        },

        // form modal state; editing is null when adding a post
        editing: null,
        form: {},
        formErrors: {},
        formError: null,
        saving: false,
        // the colour the Colour button puts on the selection
        color: '#e5a50a',
        // the body as the server renders it for the game client
        previewHTML: '',
        previewing: false,
        // counts preview requests, so a late answer to an old one is dropped
        previewSeq: 0,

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

        // readFromURL takes the page and the filter from the URL's query,
        // so a link or a reload shows the same list.
        readFromURL() {
            const q = new URL(window.location.href).searchParams;

            const page = parseInt(q.get('page') || '', 10);
            this.pagination.page = Number.isFinite(page) && page > 0 ? page : 1;

            const kind = q.get('kind');
            if (this.kinds.some((k) => k.value === kind)) this.filters.kind = kind;
        },

        // writeToURL keeps the page and the filter in the URL's query,
        // leaving out what is the default.
        writeToURL() {
            const url = new URL(window.location.href);
            const set = (key, value, def) => {
                if (value === def) url.searchParams.delete(key);
                else url.searchParams.set(key, String(value));
            };

            set('page', this.pagination.page, 1);
            set('kind', this.filters.kind, '');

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
                    scheduled: 'true',
                });
                if (this.filters.kind) params.set('kind', this.filters.kind);

                const response = await fetch(`/api/posts/?${params}`);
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
                console.error('Error loading posts:', error);
                this.error = 'Failed to load posts. Please try again.';
            } finally {
                this.loading = false;
            }
        },

        async setKind(value) {
            if (this.filters.kind === value) return;
            this.filters.kind = value;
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

        kindLabel(kind) {
            return { announcement: 'Announcement', changelog: 'Changelog' }[kind] || kind;
        },

        isScheduled(post) {
            return new Date(post.published) > new Date();
        },

        // toLocalInput is the time as a datetime-local input takes it, in
        // the browser's time zone.
        toLocalInput(iso) {
            const d = new Date(iso);
            if (isNaN(d)) return '';
            const pad = (n) => String(n).padStart(2, '0');
            return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}` +
                `T${pad(d.getHours())}:${pad(d.getMinutes())}`;
        },

        openAdd() {
            this.editing = null;
            this.form = {
                kind: 'announcement',
                title: '',
                body: '',
                version: '',
                highlight: false,
                // empty publishes it when saved
                published: '',
            };
            this.openForm();
        },

        openEdit(post) {
            this.editing = post;
            this.form = {
                kind: post.kind,
                title: post.title,
                body: post.body,
                version: post.version || '',
                highlight: post.highlight,
                published: this.toLocalInput(post.published),
            };
            this.openForm();
        },

        openForm() {
            this.formErrors = {};
            this.formError = null;
            this.previewHTML = '';
            this.$refs.formModal.showModal();
            // The body could not be measured while the modal was closed.
            this.$nextTick(() => this.fitBody());
            this.renderPreview();
        },

        // fitBody makes the body field as tall as its text, so it never
        // scrolls; its min-height keeps it from getting smaller than that.
        fitBody() {
            const ta = this.$refs.body;
            if (!ta) return;
            ta.style.height = 'auto';
            // scrollHeight leaves out the borders, which the height counts.
            ta.style.height = `${ta.scrollHeight + ta.offsetHeight - ta.clientHeight}px`;
        },

        // renderPreview asks the server for the HTML the body renders to,
        // which is what the game client draws, and shows it; or shows what
        // in the body the client cannot draw.
        async renderPreview() {
            const seq = ++this.previewSeq;
            const body = this.form.body;
            if (!body.trim()) {
                this.previewHTML = '';
                delete this.formErrors.body;
                return;
            }

            this.previewing = true;
            try {
                const resp = await fetch('/api/posts/preview/', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ body }),
                });
                const payload = await resp.json().catch(() => ({}));
                if (seq !== this.previewSeq) return;

                if (resp.status === 422 && payload.input_errors) {
                    this.formErrors = { ...this.formErrors, body: payload.input_errors.body };
                    return;
                }
                if (!resp.ok) throw new Error(payload.error || `HTTP error! status: ${resp.status}`);

                const { body: _, ...rest } = this.formErrors;
                this.formErrors = rest;
                this.previewHTML = payload.html;
            } catch (e) {
                console.error('Error rendering preview:', e);
            } finally {
                if (seq === this.previewSeq) this.previewing = false;
            }
        },

        // setBody replaces the body, keeps the selection from start to end
        // and renders the preview again.
        setBody(value, start, end) {
            this.form.body = value;
            this.$nextTick(() => {
                const ta = this.$refs.body;
                ta.focus();
                ta.setSelectionRange(start, end);
            });
            this.renderPreview();
        },

        // wrapSelection puts before and after around the selected text.
        wrapSelection(before, after) {
            const ta = this.$refs.body;
            const { selectionStart: s, selectionEnd: e } = ta;
            const v = this.form.body;
            this.setBody(v.slice(0, s) + before + v.slice(s, e) + after + v.slice(e),
                s + before.length, e + before.length);
        },

        // prefixLines starts each selected line with prefix.
        prefixLines(prefix) {
            const ta = this.$refs.body;
            const v = this.form.body;
            const start = v.lastIndexOf('\n', ta.selectionStart - 1) + 1;
            const end = ta.selectionEnd;
            const lines = v.slice(start, end).split('\n').map((l) => prefix + l).join('\n');
            this.setBody(v.slice(0, start) + lines + v.slice(end), start, start + lines.length);
        },

        // insertRule puts a rule, on lines of its own, at the cursor.
        insertRule() {
            const ta = this.$refs.body;
            const v = this.form.body;
            const at = ta.selectionEnd;
            const rule = '\n\n---\n\n';
            this.setBody(v.slice(0, at) + rule + v.slice(at), at + rule.length, at + rule.length);
        },

        closeForm() {
            this.$refs.formModal.close();
        },

        async save() {
            if (this.saving) return;
            this.saving = true;
            this.formErrors = {};
            this.formError = null;

            const body = {
                kind: this.form.kind,
                title: this.form.title,
                body: this.form.body,
                version: this.form.kind === 'changelog' ? this.form.version : '',
                highlight: this.form.highlight,
            };
            if (this.form.published) {
                body.published = new Date(this.form.published).toISOString();
            } else if (this.editing) {
                // Cleared on edit: publish it now.
                body.published = new Date().toISOString();
            }

            try {
                const resp = await fetch(this.editing ? `/api/posts/${this.editing.id}/` : '/api/posts/', {
                    method: this.editing ? 'PATCH' : 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(body),
                });
                const payload = await resp.json().catch(() => ({}));

                if (resp.status === 422 && payload.input_errors) {
                    this.formErrors = payload.input_errors;
                    return;
                }
                if (!resp.ok) {
                    throw new Error(payload.error || `HTTP error! status: ${resp.status}`);
                }

                this.closeForm();
                if (!this.editing) this.pagination.page = 1;
                await this.loadData();
            } catch (e) {
                console.error('Error saving post:', e);
                this.formError = 'Failed to save the post: ' + e.message;
            } finally {
                this.saving = false;
            }
        },

        async remove(post) {
            if (this.deleting[post.id]) return;
            if (!confirm(`Delete "${post.title}"? This cannot be undone.`)) return;

            this.deleting[post.id] = true;
            try {
                const resp = await fetch(`/api/posts/${post.id}/`, { method: 'DELETE' });
                if (!resp.ok && resp.status !== 404) {
                    throw new Error(`HTTP error! status: ${resp.status}`);
                }

                // The page emptied: show the one before.
                if (this.data.data.length === 1 && this.pagination.page > 1) {
                    this.pagination.page--;
                }
                await this.loadData();
            } catch (e) {
                console.error('Error deleting post:', e);
                alert('Failed to delete the post. Please try again.');
            } finally {
                delete this.deleting[post.id];
            }
        },
    };
};
