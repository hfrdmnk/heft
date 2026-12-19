<script lang="ts">
    const today = new Date().toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' });
</script>

<main>
    <h1>{today}</h1>
</main>
