import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

void createInertiaApp({
    serverHead: true,
    // The progress bar injects an inline <style>, which the CSP refuses.
    progress: false,
});
