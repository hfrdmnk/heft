import { daysAgo } from './day';
import type { Data, Line } from './store.svelte';

// Dev builds start with a few past days and routines, so suggestions, arrows and PRs have something to work from.

function lines(text: string): Line[] {
    return text.split('\n').map((line) => ({ text: line }));
}

export function sample(): Data {
    return {
        days: {
            [daysAgo(7)]: lines(
                'Squat 5x85kg\nSquat 5x85kg\nDead lift 5x110kg\nDead lift 5x110kg\n\nPlank 40s\nPlank 40s\n\nRun 2km 11:20',
            ),
            [daysAgo(4)]: lines(
                'Bench press 8x60kg\nBench press 8x60kg\nBench press 8x57.5kg\n\nPush ups 25\nPush ups 18\n\nPull ups 8\nPull ups 7\n\nCouch stretch 2min',
            ),
            [daysAgo(2)]: lines(
                'Squat 5x90kg\nSquat 5x90kg\nDead lift 5x115kg\nLeg press 10x80kg\nLeg curl 12x40kg\n\nPlank 45s\n\nRun 2km 10:48',
            ),
        },
        routines: [
            {
                title: 'Push day',
                lines: ['Bench press', 'Bench press', 'Bench press', 'Shoulder press', 'Shoulder press', 'Push ups'],
            },
            {
                title: 'Pull day',
                lines: [
                    'Barbell row',
                    'Barbell row',
                    'Barbell row',
                    'Lat pulldown',
                    'Lat pulldown',
                    'Lat pulldown',
                    'Face pull 12x15kg',
                    'Face pull 12x15kg',
                    'Biceps curl',
                    'Biceps curl',
                    'Dead hang 40s',
                ],
            },
            { title: 'Leg day', lines: ['Squat', 'Squat', 'Squat', 'Leg press', 'Leg press', 'Leg curl', 'Leg curl'] },
            { title: 'Mobility', lines: ['Couch stretch 2min', 'Couch stretch 2min', 'Dead hang 40s'] },
        ],
    };
}
